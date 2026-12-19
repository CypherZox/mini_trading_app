package prices_test

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices"
	"github.com/coder/websocket"
	"go.uber.org/zap"
)

func q(symbol string, price float64) prices.Quote {
	return prices.Quote{Symbol: symbol, Price: price, Basis: prices.BasisTrade, AsOf: time.Now(), Source: prices.SourceWS}
}

// connect registers a fake client that is ready and tracks symbols.
func connect(h prices.Hub, symbols ...string) (*fakeConn, uint64) {
	c := newFakeConn()
	id := h.Register(c, "req-1")
	h.Ready(id)
	if len(symbols) > 0 {
		h.Track(id, symbols)
	}
	return c, id
}

// FR-023, research R8: within 100 ms, only the latest quote per symbol is sent, in one batch.
func TestHub_BatchesLatestPerSymbol(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, _ := connect(h, "AAPL", "MSFT")
		c.received(t) // ready

		for i := range 10 {
			h.Publish(q("AAPL", float64(100+i)))
			time.Sleep(5 * time.Millisecond)
		}
		h.Publish(q("MSFT", 400))
		time.Sleep(60 * time.Millisecond) // past the 100 ms tick

		got := c.received(t)
		if len(got) != 1 || got[0].typ() != "quotes" {
			t.Fatalf("got %v, want one quotes batch", types(got))
		}
		if syms := quoteSymbols(got[0]); !slices.Equal(syms, []string{"AAPL", "MSFT"}) {
			t.Fatalf("batch symbols %v, want [AAPL MSFT]", syms)
		}
		if p := quoteField(got[0], 0, "price"); p != 109.0 {
			t.Errorf("AAPL price %v, want the latest, 109", p)
		}

		time.Sleep(time.Second)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("nothing published, but got %v", types(got))
		}
	})
}

// FR-024: quotes reach only the clients tracking the symbol.
func TestHub_PublishReachesOnlySubscribers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		a, aID := connect(h, "AAPL")
		b, _ := connect(h, "MSFT")
		a.received(t)
		b.received(t)

		h.Publish(q("AAPL", 101))
		time.Sleep(100 * time.Millisecond)
		if got := a.received(t); len(got) != 1 {
			t.Errorf("subscriber got %v, want one batch", types(got))
		}
		if got := b.received(t); len(got) != 0 {
			t.Errorf("other client got %v, want nothing", types(got))
		}

		h.Untrack(aID, []string{"AAPL"})
		h.Publish(q("AAPL", 102))
		time.Sleep(100 * time.Millisecond)
		if got := a.received(t); len(got) != 0 {
			t.Errorf("after untrack got %v, want nothing", types(got))
		}
	})
}

// Research R8: control messages go out in order, before the quotes of the same tick.
func TestHub_ControlBeforeQuotes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h, "AAPL")

		h.Publish(q("AAPL", 101))
		h.Status(prices.StatusReconnecting)
		h.SendError(id, "symbol_limit", []string{"NFLX"})
		h.Unavailable([]string{"AAPL", "ZZZZ"})
		h.Snapshot(id, []prices.Quote{q("AAPL", 101)})
		time.Sleep(100 * time.Millisecond)

		got := c.received(t)
		want := []string{"ready", "status", "error", "unavailable", "snapshot", "quotes"}
		if !slices.Equal(types(got), want) {
			t.Fatalf("got %v, want %v", types(got), want)
		}
		if got[1].m["upstream"] != "reconnecting" {
			t.Errorf("status = %v", got[1].m)
		}
		if got[2].m["code"] != "symbol_limit" || got[2].m["message"] == "" || len(got[2].m["symbols"].([]any)) != 1 {
			t.Errorf("error = %v", got[2].m)
		}
		if syms := got[3].m["symbols"].([]any); len(syms) != 1 || syms[0] != "AAPL" {
			t.Errorf("unavailable = %v, want only the tracked AAPL", got[3].m)
		}
	})
}

// Contract: status follows ready when the upstream isn't live.
func TestHub_ReadySendsStatusWhenNotLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		live, _ := connect(h)
		if got := types(live.received(t)); !slices.Equal(got, []string{"ready"}) {
			t.Fatalf("live: got %v, want [ready]", got)
		}

		h.Status(prices.StatusUnavailable)
		live.received(t)
		late, _ := connect(h)
		got := late.received(t)
		if !slices.Equal(types(got), []string{"ready", "status"}) || got[1].m["upstream"] != "unavailable" {
			t.Fatalf("got %v, want ready then status unavailable", types(got))
		}
	})
}

// Contract: sentAt is when the batch was written; asOf is the price's time; both in ms.
func TestHub_TimesInMilliseconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, _ := connect(h, "AAPL")
		c.received(t)

		asOf := time.Now().Add(-time.Minute)
		h.Publish(prices.Quote{Symbol: "AAPL", Price: 101, Basis: prices.BasisTrade, AsOf: asOf, Source: prices.SourceWS})
		time.Sleep(100 * time.Millisecond)
		got := c.received(t)
		if len(got) != 1 {
			t.Fatalf("got %v", types(got))
		}
		if v := quoteField(got[0], 0, "asOf"); v != float64(asOf.UnixMilli()) {
			t.Errorf("asOf = %v, want %d", v, asOf.UnixMilli())
		}
		if v := quoteField(got[0], 0, "sentAt"); v != float64(got[0].at.UnixMilli()) {
			t.Errorf("sentAt = %v, want the write time %d", v, got[0].at.UnixMilli())
		}
		for _, field := range []string{"bid", "ask", "previousClose"} {
			if v, ok := got[0].m["data"].([]any)[0].(map[string]any)[field]; !ok || v != nil {
				t.Errorf("%s = %v (present %v), want null", field, v, ok)
			}
		}
	})
}

// Constitution VII, research R8: a client that stops reading is closed after the 5 s write
// timeout; the others keep getting their batches on time.
func TestHub_SlowClientIsolated(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		slow, _ := connect(h, "AAPL")
		fast, _ := connect(h, "AAPL")
		slow.received(t)
		fast.received(t)
		slow.block.Store(true)
		start := time.Now()

		time.Sleep(50 * time.Millisecond) // publish between ticks, never on one
		for i := range 50 {
			h.Publish(q("AAPL", float64(i)))
			time.Sleep(100 * time.Millisecond)
		}
		got := fast.received(t)
		if len(got) != 50 {
			t.Fatalf("fast client got %d batches in 5 s, want 50", len(got))
		}
		for i, m := range got {
			if late := m.at.Sub(start) - time.Duration(i+1)*100*time.Millisecond; late != 0 {
				t.Fatalf("batch %d was %v late", i, late)
			}
		}

		time.Sleep(100 * time.Millisecond) // the first blocked write started at 100 ms
		synctest.Wait()
		if code, reason, ok := slow.closedWith(); !ok || code != websocket.StatusPolicyViolation || reason != "slow_client" {
			t.Fatalf("slow client close = %v %q %v, want 1008 slow_client", code, reason, ok)
		}
		if _, _, ok := fast.closedWith(); ok {
			t.Fatal("fast client was closed")
		}
	})
}

// Research R8: a full control queue (16) closes that client at once.
func TestHub_FullControlQueueClosesClient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h)
		other, otherID := connect(h)
		c.received(t)
		other.received(t)
		c.block.Store(true)

		// The writer takes at most one batch before it blocks, so 40 always overflows 16.
		for range 40 {
			h.SendError(id, "bad_request", nil)
		}
		h.SendError(otherID, "bad_request", nil)
		synctest.Wait()
		if code, reason, ok := c.closedWith(); !ok || code != websocket.StatusPolicyViolation || reason != "slow_client" {
			t.Fatalf("close = %v %q %v, want 1008 slow_client", code, reason, ok)
		}
		if got := other.received(t); len(got) != 1 {
			t.Errorf("other client got %v, want its error", types(got))
		}
	})
}

// FR-028, FR-030: an error that ends the socket is written, then the socket closes with it.
func TestHub_CloseWithError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h)
		h.CloseWithError(id, "token_expired")
		got := c.received(t)
		if !slices.Equal(types(got), []string{"ready", "error"}) || got[1].m["code"] != "token_expired" {
			t.Fatalf("got %v, want ready then error token_expired", got)
		}
		if code, reason, ok := c.closedWith(); !ok || code != websocket.StatusPolicyViolation || reason != "token_expired" {
			t.Fatalf("close = %v %q %v, want 1008 token_expired", code, reason, ok)
		}
	})
}

// Research R12: Remove stops delivery and waits for the writer; CloseAll closes the rest
// with 1001 and returns once every writer has exited.
func TestHub_RemoveAndCloseAll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		a, aID := connect(h, "AAPL")
		b, _ := connect(h, "AAPL")
		c, _ := connect(h)
		if n := h.Count(); n != 3 {
			t.Fatalf("Count = %d, want 3", n)
		}

		h.Remove(aID)
		if n := h.Count(); n != 2 {
			t.Fatalf("Count after Remove = %d, want 2", n)
		}
		a.received(t)
		h.Publish(q("AAPL", 1))
		time.Sleep(100 * time.Millisecond)
		if got := a.received(t); len(got) != 0 {
			t.Errorf("removed client got %v", types(got))
		}

		h.CloseAll()
		for _, conn := range []*fakeConn{b, c} {
			if code, _, ok := conn.closedWith(); !ok || code != websocket.StatusGoingAway {
				t.Errorf("close = %v %v, want 1001", code, ok)
			}
		}
	})
}
