package alpaca_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca/alpacatest"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca/mocks"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

const eventTimeout = 5 * time.Second

// event is one handler call, recorded in order.
type event struct {
	kind    string // "trade", "quote", "state", "rejected"
	symbol  string
	trade   alpaca.Trade
	quote   alpaca.Quote
	state   alpaca.StreamState
	symbols []string
	reason  alpaca.RejectReason
}

// newHandler returns a generated mock handler that records every call into a channel.
func newHandler(t *testing.T) (*mocks.MockStreamHandler, chan event) {
	t.Helper()
	h := mocks.NewMockStreamHandler(gomock.NewController(t))
	events := make(chan event, 256)
	h.EXPECT().OnTrade(gomock.Any(), gomock.Any()).AnyTimes().Do(func(s string, tr alpaca.Trade) {
		events <- event{kind: "trade", symbol: s, trade: tr}
	})
	h.EXPECT().OnQuote(gomock.Any(), gomock.Any()).AnyTimes().Do(func(s string, q alpaca.Quote) {
		events <- event{kind: "quote", symbol: s, quote: q}
	})
	h.EXPECT().OnState(gomock.Any()).AnyTimes().Do(func(st alpaca.StreamState) {
		events <- event{kind: "state", state: st}
	})
	h.EXPECT().OnRejected(gomock.Any(), gomock.Any()).AnyTimes().Do(func(s []string, r alpaca.RejectReason) {
		events <- event{kind: "rejected", symbols: s, reason: r}
	})
	return h, events
}

// next waits for the next handler call (real sockets only; never inside a synctest bubble).
func next(t *testing.T, events chan event) event {
	t.Helper()
	select {
	case e := <-events:
		return e
	case <-time.After(eventTimeout):
		t.Fatal("no handler call within the timeout")
		return event{}
	}
}

func wantState(t *testing.T, events chan event, want alpaca.StreamState) {
	t.Helper()
	if e := next(t, events); e.kind != "state" || e.state != want {
		t.Fatalf("got %+v, want state %v", e, want)
	}
}

// startReal runs a Stream against the fake Alpaca with 1 ms reconnect delays.
func startReal(t *testing.T, fake *alpacatest.Stream, h alpaca.StreamHandler, symbols ...string) alpaca.Stream {
	t.Helper()
	s := alpaca.NewTestStream(alpaca.Config{StreamURL: fake.URL(), APIKey: "key-id", SecretKey: "secret"}, zap.NewNop(), nil, time.Millisecond)
	if len(symbols) > 0 {
		s.Subscribe(symbols)
	}
	run(t, s, h)
	return s
}

// run starts s.Run and makes the test wait for it to return at cleanup.
func run(t *testing.T, s alpaca.Stream, h alpaca.StreamHandler) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, h) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Run returned %v, want context.Canceled", err)
		}
	})
}

func wantAction(t *testing.T, got alpacatest.Action, action string, symbols ...string) {
	t.Helper()
	if got.Action != action || !slices.Equal(got.Trades, symbols) || !slices.Equal(got.Quotes, symbols) {
		t.Fatalf("got %+v, want %s of %v on trades and quotes", got, action, symbols)
	}
}

// R4, dtos.md §1: auth with the configured keys, then one subscribe of both channels.
func TestStream_AuthThenSubscribesBothChannels(t *testing.T) {
	fake := alpacatest.NewStream(t)
	h, events := newHandler(t)
	startReal(t, fake, h, "MSFT", "AAPL")

	if a := fake.Next(t); a.Action != "auth" || a.Key != "[set]" || a.Secret != "[set]" {
		t.Fatalf("first action = %+v, want auth with key and secret", a)
	}
	wantAction(t, fake.Next(t), "subscribe", "AAPL", "MSFT")
	wantState(t, events, alpaca.StreamConnected)
}

// R3: changes go out one request at a time, in order; the reply moves to the next one.
func TestStream_UnsubscribeThenResubscribe(t *testing.T) {
	fake := alpacatest.NewStream(t)
	h, events := newHandler(t)
	s := startReal(t, fake, h, "AAPL")
	fake.Next(t) // auth
	fake.Next(t) // subscribe
	wantState(t, events, alpaca.StreamConnected)

	s.Unsubscribe([]string{"AAPL"})
	wantAction(t, fake.Next(t), "unsubscribe", "AAPL")
	s.Subscribe([]string{"AAPL"})
	wantAction(t, fake.Next(t), "subscribe", "AAPL")
}

// R5, dtos.md §1: one frame can mix trades and quotes; each is delivered in order, decoded.
func TestStream_RoutesMixedFrame(t *testing.T) {
	fake := alpacatest.NewStream(t)
	h, events := newHandler(t)
	startReal(t, fake, h, "AAPL", "MSFT")
	fake.Next(t)
	fake.Next(t)
	wantState(t, events, alpaca.StreamConnected)

	fake.Send(t, `[
	  {"T":"t","S":"AAPL","i":96921,"x":"V","p":337.56,"s":40,"c":["@"],"z":"C","t":"2026-12-18T15:30:00.123456789Z"},
	  {"T":"q","S":"MSFT","bx":"V","bp":401.1,"bs":2,"ax":"V","ap":401.3,"as":1,"c":["R"],"z":"C","t":"2026-12-18T15:30:00.5Z"},
	  {"T":"t","S":"MSFT","i":7,"x":"V","p":401.2,"s":1,"c":["@"],"z":"C","t":"2026-12-18T15:30:01Z"}
	]`)

	e := next(t, events)
	if e.kind != "trade" || e.symbol != "AAPL" || e.trade.Price != 337.56 || e.trade.ID != 96921 ||
		!e.trade.Timestamp.Equal(time.Date(2026, 12, 18, 15, 30, 0, 123456789, time.UTC)) {
		t.Fatalf("first = %+v, want AAPL trade 337.56 at .123456789", e)
	}
	e = next(t, events)
	if e.kind != "quote" || e.symbol != "MSFT" || e.quote.BidPrice != 401.1 || e.quote.AskPrice != 401.3 {
		t.Fatalf("second = %+v, want MSFT quote 401.1/401.3", e)
	}
	if e = next(t, events); e.kind != "trade" || e.symbol != "MSFT" || e.trade.Price != 401.2 {
		t.Fatalf("third = %+v, want MSFT trade 401.2", e)
	}
}

// R3: a symbol left out of the reply is reported as rejected-invalid.
func TestStream_LeftOutSymbolIsRejected(t *testing.T) {
	fake := alpacatest.NewStream(t)
	fake.LeaveOut("ZZZZ")
	h, events := newHandler(t)
	startReal(t, fake, h, "AAPL", "ZZZZ")
	fake.Next(t)
	fake.Next(t)

	e := next(t, events)
	if e.kind != "rejected" || !slices.Equal(e.symbols, []string{"ZZZZ"}) || e.reason != alpaca.RejectInvalid {
		t.Fatalf("got %+v, want ZZZZ rejected as invalid", e)
	}
	wantState(t, events, alpaca.StreamConnected)
}

// R3: error 400 to a subscribe rejects every symbol of that request.
func TestStream_Error400RejectsRequest(t *testing.T) {
	fake := alpacatest.NewStream(t)
	h, events := newHandler(t)
	s := startReal(t, fake, h, "AAPL")
	fake.Next(t)
	fake.Next(t)
	wantState(t, events, alpaca.StreamConnected)

	fake.FailNextSubscribe(400)
	s.Subscribe([]string{"Y", "X"})
	wantAction(t, fake.Next(t), "subscribe", "X", "Y")
	e := next(t, events)
	if e.kind != "rejected" || !slices.Equal(e.symbols, []string{"X", "Y"}) || e.reason != alpaca.RejectInvalid {
		t.Fatalf("got %+v, want X and Y rejected as invalid", e)
	}
}

// R2: 405 rejects the request's symbols as over the limit; Alpaca's list is unchanged.
func TestStream_Error405RejectsLimit(t *testing.T) {
	fake := alpacatest.NewStream(t)
	fake.SetLimit(2)
	h, events := newHandler(t)
	s := startReal(t, fake, h, "AAPL")
	fake.Next(t)
	fake.Next(t)
	wantState(t, events, alpaca.StreamConnected)

	s.Subscribe([]string{"MSFT"})
	fake.Next(t)
	e := next(t, events)
	if e.kind != "rejected" || !slices.Equal(e.symbols, []string{"MSFT"}) || e.reason != alpaca.RejectLimit {
		t.Fatalf("got %+v, want MSFT rejected over the limit", e)
	}
	if got := fake.Subscribed(); !slices.Equal(got, []string{"AAPL"}) {
		t.Errorf("Alpaca's list = %v, want [AAPL]", got)
	}
}

// R4: 402 means bad keys: report authFailed and never dial again.
func TestStream_AuthFailedStopsDialling(t *testing.T) {
	fake := alpacatest.NewStream(t)
	fake.FailAuth(402, 100)
	h, events := newHandler(t)
	startReal(t, fake, h, "AAPL")
	fake.Next(t)

	wantState(t, events, alpaca.StreamAuthFailed)
	if n := fake.Connections(); n != 1 {
		t.Errorf("%d connections, want 1", n)
	}
}

// R4: 406 (another connection on the account) backs off, reconnects and resubscribes.
func TestStream_ConnectionLimitReconnects(t *testing.T) {
	fake := alpacatest.NewStream(t)
	fake.FailAuth(406, 1)
	h, events := newHandler(t)
	startReal(t, fake, h, "AAPL")
	fake.Next(t) // refused auth

	wantState(t, events, alpaca.StreamReconnecting)
	fake.Next(t) // auth on the second connection
	wantAction(t, fake.Next(t), "subscribe", "AAPL")
	wantState(t, events, alpaca.StreamConnected)
	if n := fake.Connections(); n != 2 {
		t.Errorf("%d connections, want 2", n)
	}
}

// R4: a dropped connection reports reconnecting, then resubscribes the whole current set.
func TestStream_DropResubscribesWholeSet(t *testing.T) {
	fake := alpacatest.NewStream(t)
	h, events := newHandler(t)
	s := startReal(t, fake, h, "AAPL")
	fake.Next(t)
	fake.Next(t)
	wantState(t, events, alpaca.StreamConnected)
	s.Subscribe([]string{"MSFT"})
	wantAction(t, fake.Next(t), "subscribe", "MSFT")

	fake.Drop()
	wantState(t, events, alpaca.StreamReconnecting)
	fake.Next(t) // auth
	wantAction(t, fake.Next(t), "subscribe", "AAPL", "MSFT")
	wantState(t, events, alpaca.StreamConnected)
}

// --- Time-dependent behaviour: channel-backed connections inside synctest (research R10). ---

var errDial = errors.New("dial refused")

// fakeConn is the client's end of a connection; the test plays Alpaca through it.
type fakeConn struct {
	toClient chan []byte
	toServer chan []byte
	closed   chan struct{}
	once     sync.Once
}

func newFakeConn() *fakeConn {
	return &fakeConn{toClient: make(chan []byte, 16), toServer: make(chan []byte, 16), closed: make(chan struct{})}
}

func (c *fakeConn) Read(ctx context.Context) ([]byte, error) {
	select {
	case b := <-c.toClient:
		return b, nil
	case <-c.closed:
		return nil, errors.New("closed")
	case <-ctx.Done():
		_ = c.Close() // the real connection closes when a read is cancelled
		return nil, ctx.Err()
	}
}

func (c *fakeConn) Write(ctx context.Context, b []byte) error {
	select {
	case c.toServer <- b:
		return nil
	case <-c.closed:
		return errors.New("closed")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *fakeConn) Close() error { c.once.Do(func() { close(c.closed) }); return nil }

func (c *fakeConn) send(frame string) { c.toClient <- []byte(frame) }

// sent returns what the client wrote since the last call, after everything has settled.
func (c *fakeConn) sent() []string {
	synctest.Wait()
	var out []string
	for {
		select {
		case b := <-c.toServer:
			out = append(out, string(b))
		default:
			return out
		}
	}
}

func (c *fakeConn) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

// handshake plays Alpaca's side up to the first subscription reply.
func (c *fakeConn) handshake(t *testing.T, symbols string) {
	t.Helper()
	c.send(`[{"T":"success","msg":"connected"}]`)
	if got := c.sent(); len(got) != 1 {
		t.Fatalf("after connected, client sent %v, want one auth", got)
	}
	c.send(`[{"T":"success","msg":"authenticated"}]`)
	if got := c.sent(); len(got) != 1 {
		t.Fatalf("after authenticated, client sent %v, want one subscribe", got)
	}
	c.send(fmt.Sprintf(`[{"T":"subscription","trades":%s,"quotes":%s,"bars":[]}]`, symbols, symbols))
	synctest.Wait()
}

// dialer hands out the connections or errors the test queues, recording when each dial happened.
type dialer struct {
	results chan any // *fakeConn or error
	times   []time.Time
	mu      sync.Mutex
}

func newDialer() *dialer { return &dialer{results: make(chan any, 64)} }

func (d *dialer) dial(ctx context.Context) (alpaca.StreamConn, error) {
	d.mu.Lock()
	d.times = append(d.times, time.Now())
	d.mu.Unlock()
	select {
	case r := <-d.results:
		if c, ok := r.(*fakeConn); ok {
			return c, nil
		}
		return nil, r.(error)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (d *dialer) dials() []time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.times)
}

func startFake(t *testing.T, d *dialer, h alpaca.StreamHandler) alpaca.Stream {
	t.Helper()
	s := alpaca.NewTestStream(alpaca.Config{APIKey: "key-id", SecretKey: "secret"}, zap.NewNop(), d.dial, time.Second)
	run(t, s, h)
	return s
}

// FR-001: nothing connects until the first symbol is wanted.
func TestStream_NoDialBeforeFirstSubscribe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _ := newHandler(t)
		d := newDialer()
		s := startFake(t, d, h)

		time.Sleep(time.Hour)
		synctest.Wait()
		if n := len(d.dials()); n != 0 {
			t.Fatalf("%d dials before any subscription, want 0", n)
		}

		d.results <- newFakeConn()
		s.Subscribe([]string{"AAPL"})
		synctest.Wait()
		if n := len(d.dials()); n != 1 {
			t.Fatalf("%d dials after the first subscription, want 1", n)
		}
	})
}

// R3: while a request waits for its reply, later changes wait too, then go out as one request.
func TestStream_OneRequestInFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _ := newHandler(t)
		d := newDialer()
		c := newFakeConn()
		d.results <- c
		s := startFake(t, d, h)
		s.Subscribe([]string{"AAPL"})
		c.handshake(t, `["AAPL"]`)

		s.Subscribe([]string{"MSFT"})
		if got := c.sent(); len(got) != 1 {
			t.Fatalf("sent %v, want one subscribe for MSFT", got)
		}
		s.Subscribe([]string{"NVDA"})
		s.Subscribe([]string{"TSLA"})
		if got := c.sent(); len(got) != 0 {
			t.Fatalf("sent %v while a request was in flight, want nothing", got)
		}

		c.send(`[{"T":"subscription","trades":["AAPL","MSFT"],"quotes":["AAPL","MSFT"],"bars":[]}]`)
		got := c.sent()
		if want := `{"action":"subscribe","trades":["NVDA","TSLA"],"quotes":["NVDA","TSLA"]}`; len(got) != 1 || got[0] != want {
			t.Fatalf("after the reply, sent %v, want [%s]", got, want)
		}
	})
}

// R4: no "authenticated" within 10 s: drop the connection and try again.
func TestStream_AuthTimeoutReconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, events := newHandler(t)
		d := newDialer()
		c := newFakeConn()
		d.results <- c
		s := startFake(t, d, h)
		s.Subscribe([]string{"AAPL"})
		c.send(`[{"T":"success","msg":"connected"}]`)
		c.sent()

		time.Sleep(9 * time.Second)
		synctest.Wait()
		if c.isClosed() {
			t.Fatal("closed before 10 s")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if !c.isClosed() {
			t.Fatal("still open 11 s after auth was sent")
		}
		if e := <-events; e.kind != "state" || e.state != alpaca.StreamReconnecting {
			t.Fatalf("got %+v, want reconnecting", e)
		}
	})
}

// R4: full-jitter backoff under a cap that doubles from 1 s and stops at 60 s; it starts again
// from 1 s once a connection authenticates.
func TestStream_BackoffCapsAndResets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _ := newHandler(t)
		d := newDialer()
		s := startFake(t, d, h)
		const failures = 12
		for range failures {
			d.results <- errDial
		}
		s.Subscribe([]string{"AAPL"})
		for len(d.dials()) < failures+1 {
			time.Sleep(time.Second)
			synctest.Wait()
		}

		times := d.dials()
		for i := 1; i < len(times); i++ {
			limit := min(60*time.Second, time.Second<<(i-1))
			if gap := times[i].Sub(times[i-1]); gap > limit {
				t.Errorf("delay before dial %d = %v, want ≤ %v", i+1, gap, limit)
			}
		}

		// The 13th dial connects; after authenticating, a drop retries within 1 s.
		c := newFakeConn()
		d.results <- c // the 13th dial is already waiting for a result
		synctest.Wait()
		c.handshake(t, `["AAPL"]`)
		before := len(d.dials())
		_ = c.Close()
		d.results <- newFakeConn()
		time.Sleep(time.Second)
		synctest.Wait()
		if after := len(d.dials()); after != before+1 {
			t.Fatalf("%d dials within 1 s of the drop, want 1", after-before)
		}
	})
}

// R4: after 402 the stream never dials again, however long it waits.
func TestStream_AuthFailedNeverRedials(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, events := newHandler(t)
		d := newDialer()
		c := newFakeConn()
		d.results <- c
		s := startFake(t, d, h)
		s.Subscribe([]string{"AAPL"})
		c.send(`[{"T":"success","msg":"connected"}]`)
		c.sent()
		c.send(`[{"T":"error","code":402,"msg":"auth failed"}]`)

		time.Sleep(time.Hour)
		synctest.Wait()
		if n := len(d.dials()); n != 1 {
			t.Fatalf("%d dials, want 1", n)
		}
		if e := <-events; e.kind != "state" || e.state != alpaca.StreamAuthFailed {
			t.Fatalf("got %+v, want authFailed", e)
		}
	})
}
