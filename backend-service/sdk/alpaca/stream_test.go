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
	kind    string // "trade", "quote", "state", "rejected", "bar", "barsRejected"
	symbol  string
	trade   alpaca.Trade
	quote   alpaca.Quote
	state   alpaca.StreamState
	symbols []string
	reason  alpaca.RejectReason
	barKind alpaca.BarKind
	bar     alpaca.Bar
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
	h.EXPECT().OnQuotesRejected(gomock.Any(), gomock.Any()).AnyTimes().Do(func(s []string, r alpaca.RejectReason) {
		events <- event{kind: "quotesRejected", symbols: s, reason: r}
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
	if got.Action != action || !slices.Equal(got.Trades, symbols) || len(got.Quotes) != 0 || len(got.Bars) != 0 {
		t.Fatalf("got %+v, want %s of %v on trades only", got, action, symbols)
	}
}

// R4, dtos.md §1: auth with the configured keys, then one subscribe of trades (feature 006:
// prices are trades only).
func TestStream_AuthThenSubscribesTrades(t *testing.T) {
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
	fake.SetLimit(1) // AAPL's trades fill it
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
	c.send(fmt.Sprintf(`[{"T":"subscription","trades":%s,"quotes":[],"bars":[]}]`, symbols))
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

		c.send(`[{"T":"subscription","trades":["AAPL","MSFT"],"quotes":[],"bars":[]}]`)
		got := c.sent()
		if want := `{"action":"subscribe","trades":["NVDA","TSLA"]}`; len(got) != 1 || got[0] != want {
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

// --- Feature 006: the bars group (research R1, R5). ---

// barHandler is a StreamHandler that also implements alpaca.BarHandler, recording into the
// same ordered event channel.
type barHandler struct {
	*mocks.MockStreamHandler
	events chan event
}

func (h barHandler) OnBar(symbol string, kind alpaca.BarKind, b alpaca.Bar) {
	h.events <- event{kind: "bar", symbol: symbol, barKind: kind, bar: b}
}

func (h barHandler) OnBarsRejected(symbols []string, reason alpaca.RejectReason) {
	h.events <- event{kind: "barsRejected", symbols: symbols, reason: reason}
}

func newBarHandler(t *testing.T) (barHandler, chan event) {
	t.Helper()
	m, events := newHandler(t)
	return barHandler{MockStreamHandler: m, events: events}, events
}

// The compile-time proof that the test handler is what the stream looks for.
var _ alpaca.BarHandler = barHandler{}

func wantBarsAction(t *testing.T, got alpacatest.Action, action string, symbols ...string) {
	t.Helper()
	if got.Action != action || len(got.Trades) != 0 || len(got.Quotes) != 0 ||
		!slices.Equal(got.Bars, symbols) || !slices.Equal(got.UpdatedBars, symbols) || !slices.Equal(got.DailyBars, symbols) {
		t.Fatalf("got %+v, want %s of %v on bars, updatedBars and dailyBars only", got, action, symbols)
	}
}

// R1, R5: b, u and d elements, mixed with trades and quotes in one frame, reach a BarHandler
// in order with every field; an element that fails to decode is skipped.
func TestStream_RoutesBarsToBarHandler(t *testing.T) {
	fake := alpacatest.NewStream(t)
	h, events := newBarHandler(t)
	s := startReal(t, fake, h, "AAPL")
	s.SubscribeBars([]string{"AAPL"})
	fake.Next(t) // auth
	wantAction(t, fake.Next(t), "subscribe", "AAPL")
	wantBarsAction(t, fake.Next(t), "subscribe", "AAPL")
	wantState(t, events, alpaca.StreamConnected)

	fake.Send(t, `[
	  {"T":"t","S":"AAPL","i":1,"x":"V","p":200.5,"s":10,"c":["@"],"z":"C","t":"2026-12-18T15:31:00.1Z"},
	  {"T":"b","S":"AAPL","o":200.1,"h":200.9,"l":199.8,"c":200.4,"v":1520,"vw":200.35,"n":42,"t":"2026-12-18T15:30:00Z"},
	  {"T":"b","S":"AAPL","o":"broken","t":"2026-12-18T15:30:00Z"},
	  {"T":"u","S":"AAPL","o":200.1,"h":201.0,"l":199.8,"c":200.4,"v":1600,"vw":200.4,"n":44,"t":"2026-12-18T15:30:00Z"},
	  {"T":"q","S":"AAPL","bx":"V","bp":200.4,"bs":1,"ax":"V","ap":200.6,"as":2,"c":["R"],"z":"C","t":"2026-12-18T15:31:00.2Z"},
	  {"T":"d","S":"AAPL","o":198,"h":201,"l":197.5,"c":200.4,"v":905000,"vw":199.9,"n":10100,"t":"2026-12-18T05:00:00Z"}
	]`)

	if e := next(t, events); e.kind != "trade" || e.trade.Price != 200.5 {
		t.Fatalf("first = %+v, want the trade", e)
	}
	e := next(t, events)
	want := alpaca.Bar{T: time.Date(2026, 12, 18, 15, 30, 0, 0, time.UTC), O: 200.1, H: 200.9, L: 199.8, C: 200.4, V: 1520, N: 42, VW: 200.35}
	if e.kind != "bar" || e.symbol != "AAPL" || e.barKind != alpaca.BarMinute || e.bar != want {
		t.Fatalf("second = %+v, want minute bar %+v", e, want)
	}
	if e = next(t, events); e.kind != "bar" || e.barKind != alpaca.BarUpdated || e.bar.V != 1600 || e.bar.N != 44 || !e.bar.T.Equal(want.T) {
		t.Fatalf("third = %+v, want the updated minute (the broken element skipped)", e)
	}
	if e = next(t, events); e.kind != "quote" || e.quote.AskPrice != 200.6 {
		t.Fatalf("fourth = %+v, want the quote", e)
	}
	e = next(t, events)
	if e.kind != "bar" || e.barKind != alpaca.BarDaily || e.bar.V != 905000 ||
		!e.bar.T.Equal(time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)) {
		t.Fatalf("fifth = %+v, want the daily bar", e)
	}
}

// R5: a handler that isn't a BarHandler gets its trades as before and never sees bars.
func TestStream_PlainHandlerIgnoresBars(t *testing.T) {
	fake := alpacatest.NewStream(t)
	h, events := newHandler(t)
	startReal(t, fake, h, "AAPL")
	fake.Next(t)
	fake.Next(t)
	wantState(t, events, alpaca.StreamConnected)

	fake.Send(t, `[
	  {"T":"b","S":"AAPL","o":1,"h":1,"l":1,"c":1,"v":1,"vw":1,"n":1,"t":"2026-12-18T15:30:00Z"},
	  {"T":"t","S":"AAPL","i":2,"x":"V","p":201,"s":1,"c":["@"],"z":"C","t":"2026-12-18T15:31:00Z"}
	]`)
	if e := next(t, events); e.kind != "trade" || e.trade.Price != 201 {
		t.Fatalf("got %+v, want only the trade", e)
	}
}

// subReply is Alpaca's full subscription list for the given trades and bars symbols.
func subReply(trades, bars string) string { return subReply3(trades, `[]`, bars) }

func subReply3(trades, quotes, bars string) string {
	return fmt.Sprintf(`[{"T":"subscription","trades":%s,"quotes":%s,"bars":%s,"updatedBars":%s,"dailyBars":%s}]`,
		trades, quotes, bars, bars, bars)
}

// connect plays Alpaca's side up to "authenticated" and returns the client's next request.
func connect(t *testing.T, c *fakeConn) []string {
	t.Helper()
	c.send(`[{"T":"success","msg":"connected"}]`)
	if got := c.sent(); len(got) != 1 {
		t.Fatalf("after connected, client sent %v, want one auth", got)
	}
	c.send(`[{"T":"success","msg":"authenticated"}]`)
	return c.sent()
}

func wantSent(t *testing.T, got []string, want string) {
	t.Helper()
	if len(got) != 1 || got[0] != want {
		t.Fatalf("sent %v, want [%s]", got, want)
	}
}

// R5: a bars request sets the three bar channels to the same sorted list and nothing else; a
// prices request names trades only.
func TestStream_BarsRequestUsesTheThreeChannels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _ := newBarHandler(t)
		d := newDialer()
		c := newFakeConn()
		d.results <- c
		s := startFake(t, d, h)
		s.Subscribe([]string{"AAPL"})
		s.SubscribeBars([]string{"TSLA", "MSFT"})

		wantSent(t, connect(t, c), `{"action":"subscribe","trades":["AAPL"]}`)
		c.send(subReply(`["AAPL"]`, `[]`))
		wantSent(t, c.sent(), `{"action":"subscribe","bars":["MSFT","TSLA"],"updatedBars":["MSFT","TSLA"],"dailyBars":["MSFT","TSLA"]}`)
		c.send(subReply(`["AAPL"]`, `["MSFT","TSLA"]`))
		if got := c.sent(); len(got) != 0 {
			t.Fatalf("sent %v after both replies, want nothing", got)
		}

		s.UnsubscribeBars([]string{"TSLA"})
		wantSent(t, c.sent(), `{"action":"unsubscribe","bars":["TSLA"],"updatedBars":["TSLA"],"dailyBars":["TSLA"]}`)
	})
}

// R5: one request in flight across both groups; then prices removals, bars removals, prices
// additions, bars additions.
func TestStream_GroupsShareOneRequestInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _ := newBarHandler(t)
		d := newDialer()
		c := newFakeConn()
		d.results <- c
		s := startFake(t, d, h)
		s.Subscribe([]string{"AAPL"})
		s.SubscribeBars([]string{"TSLA"})
		connect(t, c)
		c.send(subReply(`["AAPL"]`, `[]`))
		c.sent()
		c.send(subReply(`["AAPL"]`, `["TSLA"]`))
		c.sent()

		s.Subscribe([]string{"MSFT"})
		wantSent(t, c.sent(), `{"action":"subscribe","trades":["MSFT"]}`)
		// While MSFT waits for its reply, change everything.
		s.SubscribeBars([]string{"AMD"})
		s.Subscribe([]string{"NVDA"})
		s.UnsubscribeBars([]string{"TSLA"})
		s.Unsubscribe([]string{"AAPL"})
		if got := c.sent(); len(got) != 0 {
			t.Fatalf("sent %v while a request was in flight, want nothing", got)
		}

		c.send(subReply(`["AAPL","MSFT"]`, `["TSLA"]`))
		wantSent(t, c.sent(), `{"action":"unsubscribe","trades":["AAPL"]}`)
		c.send(subReply(`["MSFT"]`, `["TSLA"]`))
		wantSent(t, c.sent(), `{"action":"unsubscribe","bars":["TSLA"],"updatedBars":["TSLA"],"dailyBars":["TSLA"]}`)
		c.send(subReply(`["MSFT"]`, `[]`))
		wantSent(t, c.sent(), `{"action":"subscribe","trades":["NVDA"]}`)
		c.send(subReply(`["MSFT","NVDA"]`, `[]`))
		wantSent(t, c.sent(), `{"action":"subscribe","bars":["AMD"],"updatedBars":["AMD"],"dailyBars":["AMD"]}`)
	})
}

// FR-004: wanting candles alone is enough to connect; nothing connects before.
func TestStream_BarsAloneDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _ := newBarHandler(t)
		d := newDialer()
		s := startFake(t, d, h)
		time.Sleep(time.Hour)
		synctest.Wait()
		if n := len(d.dials()); n != 0 {
			t.Fatalf("%d dials before anything was wanted, want 0", n)
		}
		d.results <- newFakeConn()
		s.SubscribeBars([]string{"TSLA"})
		synctest.Wait()
		if n := len(d.dials()); n != 1 {
			t.Fatalf("%d dials after the first candle subscription, want 1", n)
		}
	})
}

// R5: a bars symbol missing from the reply's bars list is rejected as invalid, on the bars
// group only.
func TestStream_BarsLeftOutAreRejected(t *testing.T) {
	fake := alpacatest.NewStream(t)
	fake.LeaveOut("ZZZZ")
	h, events := newBarHandler(t)
	s := startReal(t, fake, h, "AAPL")
	s.SubscribeBars([]string{"AAPL", "ZZZZ"})
	fake.Next(t)
	fake.Next(t)
	wantBarsAction(t, fake.Next(t), "subscribe", "AAPL", "ZZZZ")

	e := next(t, events)
	if e.kind != "barsRejected" || !slices.Equal(e.symbols, []string{"ZZZZ"}) || e.reason != alpaca.RejectInvalid {
		t.Fatalf("got %+v, want ZZZZ's candles rejected as invalid", e)
	}
	wantState(t, events, alpaca.StreamConnected)
	if got := fake.SubscribedBars(); !slices.Equal(got, []string{"AAPL"}) {
		t.Errorf("bars = %v, want [AAPL]", got)
	}
}

// R2, R5: the fake counts 1 per trades symbol and 3 per bars symbol; a bars subscribe past the
// limit gets 405 and is rejected as limit; the prices group is untouched.
func TestStream_Error405OnBarsRejectsLimit(t *testing.T) {
	fake := alpacatest.NewStream(t)
	fake.SetLimit(5)
	h, events := newBarHandler(t)
	s := startReal(t, fake, h, "AAPL") // 1
	fake.Next(t)
	fake.Next(t)
	wantState(t, events, alpaca.StreamConnected)

	s.SubscribeBars([]string{"MSFT"}) // 1 + 3 = 4: fits
	wantBarsAction(t, fake.Next(t), "subscribe", "MSFT")
	s.SubscribeBars([]string{"NVDA"}) // 7: refused
	wantBarsAction(t, fake.Next(t), "subscribe", "NVDA")

	e := next(t, events)
	if e.kind != "barsRejected" || !slices.Equal(e.symbols, []string{"NVDA"}) || e.reason != alpaca.RejectLimit {
		t.Fatalf("got %+v, want NVDA's candles rejected over the limit", e)
	}
	if got := fake.SubscribedBars(); !slices.Equal(got, []string{"MSFT"}) {
		t.Errorf("bars = %v, want [MSFT]", got)
	}
	if got := fake.Subscribed(); !slices.Equal(got, []string{"AAPL"}) {
		t.Errorf("trades = %v, want [AAPL]", got)
	}
}

// R5: error 400 to a bars subscribe rejects that request's symbols as invalid.
func TestStream_Error400OnBarsRejectsRequest(t *testing.T) {
	fake := alpacatest.NewStream(t)
	h, events := newBarHandler(t)
	s := startReal(t, fake, h, "AAPL")
	fake.Next(t)
	fake.Next(t)
	wantState(t, events, alpaca.StreamConnected)

	fake.FailNextSubscribe(400)
	s.SubscribeBars([]string{"Y", "X"})
	wantBarsAction(t, fake.Next(t), "subscribe", "X", "Y")
	e := next(t, events)
	if e.kind != "barsRejected" || !slices.Equal(e.symbols, []string{"X", "Y"}) || e.reason != alpaca.RejectInvalid {
		t.Fatalf("got %+v, want X and Y's candles rejected as invalid", e)
	}
}

// Spec edge case, R5: after a drop, the new session resubscribes both groups, and reports
// connected only once both are confirmed.
func TestStream_ReconnectRestoresBothGroups(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, events := newBarHandler(t)
		d := newDialer()
		c := newFakeConn()
		d.results <- c
		s := startFake(t, d, h)
		s.Subscribe([]string{"AAPL"})
		s.SubscribeBars([]string{"TSLA"})
		connect(t, c)
		c.send(subReply(`["AAPL"]`, `[]`))
		c.sent()
		c.send(subReply(`["AAPL"]`, `["TSLA"]`))
		c.sent()
		if e := <-events; e.kind != "state" || e.state != alpaca.StreamConnected {
			t.Fatalf("got %+v, want connected", e)
		}

		c2 := newFakeConn()
		d.results <- c2
		_ = c.Close()
		time.Sleep(time.Second) // the first retry waits under 1 s
		synctest.Wait()
		if e := <-events; e.kind != "state" || e.state != alpaca.StreamReconnecting {
			t.Fatalf("got %+v, want reconnecting", e)
		}

		wantSent(t, connect(t, c2), `{"action":"subscribe","trades":["AAPL"]}`)
		c2.send(subReply(`["AAPL"]`, `[]`))
		wantSent(t, c2.sent(), `{"action":"subscribe","bars":["TSLA"],"updatedBars":["TSLA"],"dailyBars":["TSLA"]}`)
		select {
		case e := <-events:
			t.Fatalf("got %+v before the bars reply, want nothing", e)
		default:
		}
		c2.send(subReply(`["AAPL"]`, `["TSLA"]`))
		synctest.Wait()
		if e := <-events; e.kind != "state" || e.state != alpaca.StreamConnected {
			t.Fatalf("got %+v, want connected after both groups", e)
		}
	})
}

// --- Owner decision 2026-12-20: quotes are their own group. ---

// Quotes are subscribed on their own, after trades and before bars.
func TestStream_QuotesGroupIsSeparate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _ := newBarHandler(t)
		d := newDialer()
		c := newFakeConn()
		d.results <- c
		s := startFake(t, d, h)
		s.SubscribeBars([]string{"AAPL"})
		s.SubscribeQuotes([]string{"AAPL"})
		s.Subscribe([]string{"AAPL", "MSFT"})

		wantSent(t, connect(t, c), `{"action":"subscribe","trades":["AAPL","MSFT"]}`)
		c.send(subReply3(`["AAPL","MSFT"]`, `[]`, `[]`))
		wantSent(t, c.sent(), `{"action":"subscribe","quotes":["AAPL"]}`)
		c.send(subReply3(`["AAPL","MSFT"]`, `["AAPL"]`, `[]`))
		wantSent(t, c.sent(), `{"action":"subscribe","bars":["AAPL"],"updatedBars":["AAPL"],"dailyBars":["AAPL"]}`)
		c.send(subReply3(`["AAPL","MSFT"]`, `["AAPL"]`, `["AAPL"]`))
		if got := c.sent(); len(got) != 0 {
			t.Fatalf("sent %v after every reply, want nothing", got)
		}

		s.UnsubscribeQuotes([]string{"AAPL"})
		wantSent(t, c.sent(), `{"action":"unsubscribe","quotes":["AAPL"]}`)
	})
}

// A quotes subscribe past the limit gets 405 and is reported on the quotes group only.
func TestStream_Error405OnQuotesRejectsLimit(t *testing.T) {
	fake := alpacatest.NewStream(t)
	fake.SetLimit(1)
	h, events := newHandler(t)
	s := startReal(t, fake, h, "AAPL") // 1: full
	fake.Next(t)
	fake.Next(t)
	wantState(t, events, alpaca.StreamConnected)

	s.SubscribeQuotes([]string{"AAPL"})
	if a := fake.Next(t); a.Action != "subscribe" || !slices.Equal(a.Quotes, []string{"AAPL"}) || len(a.Trades) != 0 {
		t.Fatalf("got %+v, want a quotes-only subscribe", a)
	}
	e := next(t, events)
	if e.kind != "quotesRejected" || !slices.Equal(e.symbols, []string{"AAPL"}) || e.reason != alpaca.RejectLimit {
		t.Fatalf("got %+v, want AAPL's quotes rejected over the limit", e)
	}
	if got := fake.Subscribed(); !slices.Equal(got, []string{"AAPL"}) {
		t.Errorf("trades = %v, want [AAPL] untouched", got)
	}
}

// A reconnect restores all three groups, in order.
func TestStream_ReconnectRestoresQuotes(t *testing.T) {
	fake := alpacatest.NewStream(t)
	h, events := newBarHandler(t)
	s := startReal(t, fake, h, "AAPL")
	s.SubscribeQuotes([]string{"AAPL"})
	s.SubscribeBars([]string{"AAPL"})
	want := func() {
		t.Helper()
		fake.Next(t) // auth
		wantAction(t, fake.Next(t), "subscribe", "AAPL")
		if a := fake.Next(t); !slices.Equal(a.Quotes, []string{"AAPL"}) || len(a.Trades) != 0 {
			t.Fatalf("got %+v, want AAPL's quotes", a)
		}
		wantBarsAction(t, fake.Next(t), "subscribe", "AAPL")
		wantState(t, events, alpaca.StreamConnected)
	}
	want()
	fake.Drop()
	wantState(t, events, alpaca.StreamReconnecting)
	want()
}
