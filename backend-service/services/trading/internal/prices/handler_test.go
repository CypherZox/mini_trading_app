package prices_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices/mocks"
	"github.com/coder/websocket"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

const (
	userA = "0b0e6a4e-6d4c-4b8e-9a51-1f2d3c4b5a69"
	userB = "11111111-2222-4333-8444-555555555555"
)

var errBadToken = errors.New("invalid token")

type handlerFixture struct {
	h        prices.Handler
	hub      prices.Hub
	svc      *mocks.MockService
	verifier *mocks.MockTokenVerifier
}

func newHandlerFixture(t *testing.T, origins ...string) *handlerFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	f := &handlerFixture{
		hub:      prices.NewHub(zap.NewNop()),
		svc:      mocks.NewMockService(ctrl),
		verifier: mocks.NewMockTokenVerifier(ctrl),
	}
	f.h = prices.NewHandler(f.svc, f.hub, f.verifier, prices.HandlerConfig{AllowedOrigins: origins}, zap.NewNop())
	t.Cleanup(f.hub.CloseAll)
	return f
}

// token makes the verifier accept tok for user until ttl from now.
func (f *handlerFixture) token(tok, user string, ttl time.Duration) {
	f.verifier.EXPECT().VerifyWithExpiry(tok).Return(user, time.Now().Add(ttl), nil)
}

// serve runs one connection on a fake socket; the returned channel closes when it ends.
func (f *handlerFixture) serve() (*fakeConn, chan struct{}) {
	c := newFakeConn()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.h.Serve(context.Background(), c, "req-1")
	}()
	return c, done
}

// hangUp is the app closing the socket; it returns once the handler has finished.
func hangUp(c *fakeConn, done chan struct{}) {
	_ = c.Close(websocket.StatusNormalClosure, "")
	<-done
}

func wantClosed(t *testing.T, c *fakeConn, done chan struct{}, reason string) {
	t.Helper()
	synctest.Wait()
	code, got, ok := c.closedWith()
	if !ok || code != websocket.StatusPolicyViolation || got != reason {
		t.Fatalf("close = %v %q %v, want 1008 %s", code, got, ok, reason)
	}
	select {
	case <-done:
	default:
		t.Fatal("handler still running after the close")
	}
}

func wantError(t *testing.T, got []msg, code string, symbols ...string) {
	t.Helper()
	for _, m := range got {
		if m.typ() != "error" || m.m["code"] != code {
			continue
		}
		var syms []string
		if raw, ok := m.m["symbols"].([]any); ok {
			for _, s := range raw {
				syms = append(syms, s.(string))
			}
		}
		if !slices.Equal(syms, symbols) {
			t.Fatalf("error %s symbols = %v, want %v", code, syms, symbols)
		}
		return
	}
	t.Fatalf("got %v, want an error %s", types(got), code)
}

// --- Authentication (T025) ---

// FR-028, SC-006: no auth within 5 s → unauthorized, then closed.
func TestHandler_AuthTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.serve()

		time.Sleep(4*time.Second + 900*time.Millisecond)
		synctest.Wait()
		if _, _, ok := c.closedWith(); ok {
			t.Fatal("closed before 5 s")
		}
		time.Sleep(100 * time.Millisecond)
		wantError(t, c.received(t), "unauthorized")
		wantClosed(t, c, done, "unauthorized")
	})
}

// FR-028: a token the verifier refuses → unauthorized, then closed.
func TestHandler_BadToken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.verifier.EXPECT().VerifyWithExpiry("bad").Return("", time.Time{}, errBadToken)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.serve()

		c.send(`{"type":"auth","token":"bad"}`)
		wantError(t, c.received(t), "unauthorized")
		wantClosed(t, c, done, "unauthorized")
	})
}

// FR-028: any message before auth → unauthorized; the service is never asked.
func TestHandler_MessageBeforeAuth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.serve()

		c.send(`{"type":"subscribe","symbols":["AAPL"]}`)
		wantError(t, c.received(t), "unauthorized")
		wantClosed(t, c, done, "unauthorized")
	})
}

// FR-028, contract: a valid auth gets ready; status follows when the upstream isn't live.
func TestHandler_AuthReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.hub.Status(prices.StatusReconnecting)
		f.token("good", userA, 15*time.Minute)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.serve()

		c.send(`{"type":"auth","token":"good"}`)
		got := c.received(t)
		if !slices.Equal(types(got), []string{"ready", "status"}) {
			t.Fatalf("got %v, want ready then status", types(got))
		}
		hangUp(c, done)
	})
}

// FR-030: when the token expires without a fresh one → token_expired, then closed.
func TestHandler_TokenExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.token("good", userA, 15*time.Minute)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.serve()
		c.send(`{"type":"auth","token":"good"}`)
		c.received(t)

		time.Sleep(15*time.Minute - time.Second)
		synctest.Wait()
		if _, _, ok := c.closedWith(); ok {
			t.Fatal("closed before the token expired")
		}
		time.Sleep(time.Second)
		wantError(t, c.received(t), "token_expired")
		wantClosed(t, c, done, "token_expired")
	})
}

// FR-029: a fresh token on the same socket moves the expiry; subscriptions stay.
func TestHandler_ReauthExtends(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.token("first", userA, 15*time.Minute)
		f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AAPL"})
		c, done := f.serve()
		c.send(`{"type":"auth","token":"first"}`)
		c.send(`{"type":"subscribe","symbols":["AAPL"]}`)
		c.received(t)

		time.Sleep(14 * time.Minute)
		f.token("second", userA, 15*time.Minute)
		c.send(`{"type":"auth","token":"second"}`)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("re-auth answered %v, want nothing", types(got))
		}

		time.Sleep(2 * time.Minute) // past the first token's expiry
		synctest.Wait()
		if _, _, ok := c.closedWith(); ok {
			t.Fatal("closed at the first token's expiry")
		}

		f.svc.EXPECT().Drop(gomock.Any()) // only now
		time.Sleep(13 * time.Minute)      // the second token's expiry
		wantError(t, c.received(t), "token_expired")
		wantClosed(t, c, done, "token_expired")
	})
}

// Research R9: a socket belongs to one user; re-auth as another user is refused.
func TestHandler_ReauthOtherUser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.token("a", userA, 15*time.Minute)
		f.token("b", userB, 15*time.Minute)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.serve()
		c.send(`{"type":"auth","token":"a"}`)
		c.received(t)

		c.send(`{"type":"auth","token":"b"}`)
		wantError(t, c.received(t), "unauthorized")
		wantClosed(t, c, done, "unauthorized")
	})
}

// FR-029: an invalid re-auth is refused like a first one.
func TestHandler_ReauthInvalid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.token("a", userA, 15*time.Minute)
		f.verifier.EXPECT().VerifyWithExpiry("bad").Return("", time.Time{}, errBadToken)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.serve()
		c.send(`{"type":"auth","token":"a"}`)
		c.received(t)

		c.send(`{"type":"auth","token":"bad"}`)
		wantError(t, c.received(t), "unauthorized")
		wantClosed(t, c, done, "unauthorized")
	})
}

// --- Messages (T026, fake sockets) ---

// authed serves a connection that has authenticated as userA.
func (f *handlerFixture) authed(t *testing.T) (*fakeConn, chan struct{}) {
	t.Helper()
	f.token("good", userA, 15*time.Minute)
	c, done := f.serve()
	c.send(`{"type":"auth","token":"good"}`)
	c.received(t)
	return c, done
}

// FR-020, FR-022: symbols are normalised and deduplicated before the service sees them.
func TestHandler_Subscribe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AAPL", "BRK.B"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["aapl","brk.b","AAPL"]}`)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("got %v, want nothing from the handler itself (the service sends the snapshot)", types(got))
		}
		hangUp(c, done)
	})
}

// FR-004, research R2: symbols the service refuses get symbol_limit.
func TestHandler_SubscribeRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AAPL", "NFLX"}).Return([]string{"NFLX"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["AAPL","NFLX"]}`)
		wantError(t, c.received(t), "symbol_limit", "NFLX")
		hangUp(c, done)
	})
}

// FR-021, research R15: a bad symbol gets invalid_symbol; the valid ones still go through.
func TestHandler_InvalidSymbol(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AAPL"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["a b","AAPL"]}`)
		wantError(t, c.received(t), "invalid_symbol", "a b")
		hangUp(c, done)
	})
}

// FR-026, research R15: malformed, unknown or oversized requests get bad_request and the
// socket stays open.
func TestHandler_BadRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		many := make([]string, 31)
		for i := range many {
			many[i] = `"S` + strings.Repeat("A", i%5+1) + `"`
		}
		for _, m := range []string{
			`not json`,
			`{"type":"nope"}`,
			`{"type":"subscribe","symbols":[]}`,
			`{"type":"subscribe","symbols":[` + strings.Join(many, ",") + `]}`,
		} {
			c.send(m)
			wantError(t, c.received(t), "bad_request")
		}
		if _, _, ok := c.closedWith(); ok {
			t.Fatal("socket closed after bad requests")
		}
		hangUp(c, done)
	})
}

// FR-025: unsubscribe goes to the service; there is no reply.
func TestHandler_Unsubscribe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Unsubscribe(gomock.Any(), []string{"AAPL"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"unsubscribe","symbols":["aapl"]}`)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("got %v, want no reply", types(got))
		}
		hangUp(c, done)
	})
}

// Contract: every subscribe is answered by a snapshot, even when no symbol in it was valid.
func TestHandler_SubscribeAllInvalidStillSnapshots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Subscribe(gomock.Any(), gomock.Len(0))
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["a b"]}`)
		wantError(t, c.received(t), "invalid_symbol", "a b")
		hangUp(c, done)
	})
}

// --- Feature 006: the channels field (research R8). ---

// FR-003: without channels, a subscribe is a prices subscribe, exactly as before.
func TestHandler_NoChannelsMeansPrices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t) // strict: a SubscribeBars call would fail the test
		f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AAPL"})
		f.svc.EXPECT().Unsubscribe(gomock.Any(), []string{"AAPL"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["AAPL"]}`)
		c.send(`{"type":"unsubscribe","symbols":["AAPL"]}`)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("got %v, want nothing", types(got))
		}
		hangUp(c, done)
	})
}

// FR-001, research R8: channels ["bars"] subscribes candles only, with no snapshot.
func TestHandler_BarsChannelSubscribesCandles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().SubscribeBars(gomock.Any(), []string{"AAPL", "TSLA"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["aapl","TSLA"],"channels":["bars"]}`)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("got %v, want nothing (no snapshot for candles)", types(got))
		}
		hangUp(c, done)
	})
}

// Research R8: both channels go prices first, then bars; a repeated channel counts once.
func TestHandler_BothChannelsPricesFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		gomock.InOrder(
			f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AAPL"}),
			f.svc.EXPECT().SubscribeBars(gomock.Any(), []string{"AAPL"}),
			f.svc.EXPECT().Unsubscribe(gomock.Any(), []string{"AAPL"}),
			f.svc.EXPECT().UnsubscribeBars(gomock.Any(), []string{"AAPL"}),
		)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["AAPL"],"channels":["bars","prices","bars"]}`)
		c.send(`{"type":"unsubscribe","symbols":["AAPL"],"channels":["prices","bars"]}`)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("got %v, want nothing", types(got))
		}
		hangUp(c, done)
	})
}

// Research R8: a channels field that is empty, not a list of strings, or names an unknown
// channel is bad_request; nothing in the message is processed; the socket stays open.
func TestHandler_BadChannels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t) // strict: no service call is expected
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		for _, ch := range []string{`[]`, `"bars"`, `[1]`, `["candles"]`, `["prices","trades"]`, `null`, `{}`} {
			c.send(`{"type":"subscribe","symbols":["AAPL"],"channels":` + ch + `}`)
			got := c.received(t)
			if len(got) != 1 {
				t.Fatalf("channels %s: got %v, want one bad_request", ch, types(got))
			}
			wantError(t, got, "bad_request")
		}
		c.send(`{"type":"unsubscribe","symbols":["AAPL"],"channels":["nope"]}`)
		wantError(t, c.received(t), "bad_request")
		if _, _, ok := c.closedWith(); ok {
			t.Fatal("socket closed after bad channels")
		}
		hangUp(c, done)
	})
}

// FR-002: an invalid symbol is reported once, whatever the channels.
func TestHandler_InvalidSymbolOnceForBothChannels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AAPL"})
		f.svc.EXPECT().SubscribeBars(gomock.Any(), []string{"AAPL"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["a b","AAPL"],"channels":["prices","bars"]}`)
		got := c.received(t)
		if len(got) != 1 {
			t.Fatalf("got %v, want one invalid_symbol", types(got))
		}
		wantError(t, got, "invalid_symbol", "a b")
		hangUp(c, done)
	})
}

// FR-012: refused candles get symbol_limit naming the bars channel; refused prices don't
// carry a channel.
func TestHandler_BarsRefusalNamesChannel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AMD", "NVDA"}).Return([]string{"AMD"})
		f.svc.EXPECT().SubscribeBars(gomock.Any(), []string{"AMD", "NVDA"}).Return([]string{"NVDA"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["AMD","NVDA"],"channels":["prices","bars"]}`)
		got := c.received(t)
		if len(got) != 2 {
			t.Fatalf("got %v, want two errors", types(got))
		}
		if m := got[0].m; m["code"] != "symbol_limit" || m["symbols"].([]any)[0] != "AMD" {
			t.Errorf("first = %v, want symbol_limit for AMD's prices", m)
		} else if _, ok := m["channel"]; ok {
			t.Errorf("prices refusal carries a channel: %v", m)
		}
		if m := got[1].m; m["code"] != "symbol_limit" || m["channel"] != "bars" || m["symbols"].([]any)[0] != "NVDA" {
			t.Errorf("second = %v, want symbol_limit for NVDA with channel bars", m)
		}
		hangUp(c, done)
	})
}

// Research R8: unsubscribing candles the client doesn't hold is passed on (the service
// ignores it) and gets no reply.
func TestHandler_UnsubscribeBarsNoReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().UnsubscribeBars(gomock.Any(), []string{"AAPL"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"unsubscribe","symbols":["AAPL"],"channels":["bars"]}`)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("got %v, want no reply", types(got))
		}
		hangUp(c, done)
	})
}

// --- Owner decision 2026-12-20: the quotes channel (live bid and ask). ---

// A quotes subscribe also subscribes prices, which carry the quote ticks; channels go prices,
// quotes, bars, whatever order they are named in.
func TestHandler_QuotesChannelSubscribesPricesToo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		gomock.InOrder(
			f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AAPL"}),
			f.svc.EXPECT().SubscribeQuotes(gomock.Any(), []string{"AAPL"}),
		)
		gomock.InOrder(
			f.svc.EXPECT().Subscribe(gomock.Any(), []string{"TSLA"}),
			f.svc.EXPECT().SubscribeQuotes(gomock.Any(), []string{"TSLA"}),
			f.svc.EXPECT().SubscribeBars(gomock.Any(), []string{"TSLA"}),
		)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["AAPL"],"channels":["quotes"]}`)
		c.send(`{"type":"subscribe","symbols":["TSLA"],"channels":["bars","quotes","prices"]}`)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("got %v, want nothing from the handler itself", types(got))
		}
		hangUp(c, done)
	})
}

// Refused quotes are named with the quotes channel.
func TestHandler_QuotesRefusalNamesChannel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t)
		f.svc.EXPECT().Subscribe(gomock.Any(), []string{"AAPL"})
		f.svc.EXPECT().SubscribeQuotes(gomock.Any(), []string{"AAPL"}).Return([]string{"AAPL"})
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"subscribe","symbols":["AAPL"],"channels":["quotes"]}`)
		got := c.received(t)
		if len(got) != 1 {
			t.Fatalf("got %v, want one error", types(got))
		}
		if m := got[0].m; m["code"] != "symbol_limit" || m["channel"] != "quotes" || m["symbols"].([]any)[0] != "AAPL" {
			t.Errorf("error = %v, want symbol_limit for AAPL on channel quotes", m)
		}
		hangUp(c, done)
	})
}

// Unsubscribing quotes keeps the prices; unsubscribing prices is one call (the service
// releases the client's quotes on those symbols).
func TestHandler_UnsubscribeQuotes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newHandlerFixture(t) // strict
		gomock.InOrder(
			f.svc.EXPECT().UnsubscribeQuotes(gomock.Any(), []string{"AAPL"}),
			f.svc.EXPECT().Unsubscribe(gomock.Any(), []string{"AAPL"}),
		)
		f.svc.EXPECT().Drop(gomock.Any())
		c, done := f.authed(t)

		c.send(`{"type":"unsubscribe","symbols":["AAPL"],"channels":["quotes"]}`)
		c.send(`{"type":"unsubscribe","symbols":["AAPL"]}`)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("got %v, want no reply", types(got))
		}
		hangUp(c, done)
	})
}
