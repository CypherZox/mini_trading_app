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

// --- Feature 006: candle tracking and channel errors. ---

// FR-003: tracking a symbol's candles doesn't make the client receive its prices, and
// untracking candles leaves its prices alone.
func TestHub_BarTrackingIsSeparateFromPrices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h, "MSFT")
		c.received(t) // ready

		h.TrackBars(id, []string{"AAPL", "MSFT"})
		h.Publish(q("AAPL", 101))
		time.Sleep(100 * time.Millisecond)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("candle-only AAPL sent %v, want nothing", types(got))
		}

		h.UntrackBars(id, []string{"MSFT"})
		h.Publish(q("MSFT", 401))
		time.Sleep(100 * time.Millisecond)
		got := c.received(t)
		if len(got) != 1 || !slices.Equal(quoteSymbols(got[0]), []string{"MSFT"}) {
			t.Fatalf("got %v, want MSFT's price still delivered", types(got))
		}
	})
}

// FR-012, research R8: a bars refusal says which channel; a prices error is unchanged.
func TestHub_SendChannelErrorNamesBars(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h)
		c.received(t)

		h.SendChannelError(id, "symbol_limit", []string{"NVDA"}, prices.ChannelBars)
		h.SendError(id, "symbol_limit", []string{"AMD"})
		got := c.received(t)
		if len(got) != 2 {
			t.Fatalf("got %v, want two errors", types(got))
		}
		bars, plain := got[0].m, got[1].m
		if bars["code"] != "symbol_limit" || bars["channel"] != "bars" || bars["message"] == "" ||
			len(bars["symbols"].([]any)) != 1 || bars["symbols"].([]any)[0] != "NVDA" {
			t.Errorf("bars error = %v, want symbol_limit for NVDA with channel bars", bars)
		}
		if _, ok := plain["channel"]; ok || plain["code"] != "symbol_limit" {
			t.Errorf("prices error = %v, want no channel field", plain)
		}
	})
}

// FR-035, research R6: unavailable reaches clients tracking the symbol on either channel,
// once per client.
func TestHub_UnavailableReachesBothChannels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		both, bothID := connect(h, "ZZZZ")
		h.TrackBars(bothID, []string{"ZZZZ"})
		barsOnly, barsID := connect(h)
		h.TrackBars(barsID, []string{"ZZZZ", "QQQQ"})
		other, _ := connect(h, "AAPL")
		both.received(t)
		barsOnly.received(t)
		other.received(t)

		h.Unavailable([]string{"ZZZZ", "QQQQ"})
		got := both.received(t)
		if len(got) != 1 || got[0].typ() != "unavailable" || len(got[0].m["symbols"].([]any)) != 1 {
			t.Errorf("client on both channels got %v, want one unavailable naming ZZZZ once", got)
		}
		got = barsOnly.received(t)
		if len(got) != 1 || got[0].typ() != "unavailable" || len(got[0].m["symbols"].([]any)) != 2 {
			t.Errorf("candle-only client got %v, want one unavailable naming ZZZZ and QQQQ", got)
		}
		if got := other.received(t); len(got) != 0 {
			t.Errorf("unrelated client got %v, want nothing", types(got))
		}
	})
}

// --- Feature 006: candle delivery (research R7). ---

var m0 = time.Date(2026, 12, 18, 15, 30, 0, 0, time.UTC)

func minute(symbol string, i int, close float64) prices.Bar {
	return prices.Bar{Symbol: symbol, Kind: prices.BarMinute, Time: m0.Add(time.Duration(i) * time.Minute),
		Open: close, High: close, Low: close, Close: close, Volume: 100, TradeCount: 3, VWAP: close}
}

func daily(symbol string, day int, close float64) prices.Bar {
	return prices.Bar{Symbol: symbol, Kind: prices.BarDaily, Time: time.Date(2026, 12, 18+day, 5, 0, 0, 0, time.UTC),
		Open: close, High: close, Low: close, Close: close, Volume: 9000, TradeCount: 300, VWAP: close}
}

// barKeys lists a bars message's elements as "SYMBOL kind time".
func barKeys(m msg) []string {
	data, _ := m.m["data"].([]any)
	out := make([]string, len(data))
	for i, d := range data {
		b := d.(map[string]any)
		out[i] = b["symbol"].(string) + " " + b["kind"].(string) + " " + time.Unix(int64(b["time"].(float64)), 0).UTC().Format("15:04")
	}
	return out
}

func barField(m msg, i int, key string) any { return m.m["data"].([]any)[i].(map[string]any)[key] }

// FR-003, SC-006: candles reach only clients tracking that symbol's candles; a prices-only
// client never gets a bars message.
func TestHub_BarsOnlyToBarTrackers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		candles, cID := connect(h)
		h.TrackBars(cID, []string{"AAPL"})
		pricesOnly, _ := connect(h, "AAPL")
		candles.received(t)
		pricesOnly.received(t)

		h.PublishBar(minute("AAPL", 0, 200))
		h.Publish(q("AAPL", 200))
		time.Sleep(100 * time.Millisecond)

		if got := candles.received(t); !slices.Equal(types(got), []string{"bars"}) {
			t.Errorf("candle client got %v, want [bars]", types(got))
		}
		if got := pricesOnly.received(t); !slices.Equal(types(got), []string{"quotes"}) {
			t.Errorf("prices-only client got %v, want [quotes]", types(got))
		}
	})
}

// FR-030, research R7: distinct candles are separate elements of one bars message, sorted by
// symbol, kind (minute first), then time; with every field in the contract's units.
func TestHub_BarsBatchKeepsDistinctCandlesSorted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h)
		h.TrackBars(id, []string{"AAPL", "MSFT"})
		c.received(t)

		h.PublishBar(daily("AAPL", 0, 201))
		h.PublishBar(minute("MSFT", 0, 400))
		h.PublishBar(minute("AAPL", 1, 201))
		h.PublishBar(minute("AAPL", 0, 200))
		time.Sleep(100 * time.Millisecond)

		got := c.received(t)
		if len(got) != 1 || got[0].typ() != "bars" {
			t.Fatalf("got %v, want one bars message", types(got))
		}
		want := []string{"AAPL minute 15:30", "AAPL minute 15:31", "AAPL daily 05:00", "MSFT minute 15:30"}
		if keys := barKeys(got[0]); !slices.Equal(keys, want) {
			t.Fatalf("elements %v, want %v", keys, want)
		}
		first := got[0].m["data"].([]any)[0].(map[string]any)
		for k, v := range map[string]any{
			"time": float64(m0.Unix()), "open": 200.0, "high": 200.0, "low": 200.0, "close": 200.0,
			"volume": 100.0, "tradeCount": 3.0, "vwap": 200.0, "revised": false,
		} {
			if first[k] != v {
				t.Errorf("%s = %v, want %v", k, first[k], v)
			}
		}
		if len(first) != 11 {
			t.Errorf("element has %d fields, want the contract's 11: %v", len(first), first)
		}

		time.Sleep(time.Second)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("nothing published, but got %v", types(got))
		}
	})
}

// Research R7: a flush writes control messages, then candles, then quotes.
func TestHub_FlushOrderControlBarsQuotes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h, "AAPL")
		h.TrackBars(id, []string{"AAPL"})
		c.received(t)

		h.Publish(q("AAPL", 200))
		h.PublishBar(minute("AAPL", 0, 200))
		h.SendError(id, "symbol_limit", []string{"NFLX"})
		time.Sleep(100 * time.Millisecond)
		if got := types(c.received(t)); !slices.Equal(got, []string{"error", "bars", "quotes"}) {
			t.Fatalf("got %v, want [error bars quotes]", got)
		}
	})
}

// Research R7: untracking a symbol's candles drops its waiting ones.
func TestHub_UntrackBarsDropsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h)
		h.TrackBars(id, []string{"AAPL"})
		c.received(t)

		h.PublishBar(minute("AAPL", 0, 200))
		h.UntrackBars(id, []string{"AAPL"})
		time.Sleep(100 * time.Millisecond)
		if got := c.received(t); len(got) != 0 {
			t.Fatalf("got %v, want nothing", types(got))
		}
	})
}

// FR-023, FR-031: a correction replaces its unsent version; a version already sent is
// followed by the correction; replacing never counts as dropped.
func TestHub_RevisedMinuteReplacesUnsentVersion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h)
		h.TrackBars(id, []string{"AAPL"})
		c.received(t)

		first := minute("AAPL", 0, 200)
		fixed := first
		fixed.Volume, fixed.TradeCount, fixed.Revised = 150, 5, true
		if n := h.PublishBar(first) + h.PublishBar(fixed); n != 0 {
			t.Fatalf("dropped %d, want 0 for a replacement", n)
		}
		time.Sleep(100 * time.Millisecond)
		got := c.received(t)
		if len(got) != 1 || len(barKeys(got[0])) != 1 || barField(got[0], 0, "revised") != true || barField(got[0], 0, "volume") != 150.0 {
			t.Fatalf("got %v, want one element: the correction", got)
		}

		again := fixed
		again.Volume = 160
		h.PublishBar(again)
		time.Sleep(100 * time.Millisecond)
		got = c.received(t)
		if len(got) != 1 || barField(got[0], 0, "volume") != 160.0 {
			t.Fatalf("got %v, want the later correction sent too", got)
		}
	})
}

// FR-033, data-model.md Limits: a 121st waiting distinct minute evicts that symbol's oldest
// and counts as dropped; other symbols are untouched; one daily candle per symbol.
func TestHub_WaitingCandlesAreBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		c, id := connect(h)
		h.TrackBars(id, []string{"AAPL", "MSFT"})
		c.received(t)

		dropped := h.PublishBar(minute("MSFT", 0, 400))
		for i := range 121 {
			dropped += h.PublishBar(minute("AAPL", i, 200))
		}
		dropped += h.PublishBar(daily("AAPL", 0, 200))
		dropped += h.PublishBar(daily("AAPL", 1, 201)) // the next day replaces it
		if dropped != 2 {
			t.Fatalf("dropped %d, want 2 (AAPL's oldest minute and the older day)", dropped)
		}
		time.Sleep(100 * time.Millisecond)

		got := c.received(t)
		if len(got) != 1 {
			t.Fatalf("got %v, want one bars message", types(got))
		}
		keys := barKeys(got[0])
		if len(keys) != 122 || keys[0] != "AAPL minute 15:31" || keys[119] != "AAPL minute 17:30" ||
			keys[120] != "AAPL daily 05:00" || keys[121] != "MSFT minute 15:30" {
			t.Fatalf("%d elements, first %q, want 120 AAPL minutes from 15:31, 1 daily, 1 MSFT", len(keys), keys[0])
		}
		if day := barField(got[0], 120, "time"); day != float64(daily("AAPL", 1, 0).Time.Unix()) {
			t.Errorf("daily time = %v, want the newer day", day)
		}
	})
}

// FR-033, FR-032: a client that stops reading is closed by the existing 5 s rule; another
// client keeps getting candles.
func TestHub_SlowCandleClientIsolated(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := prices.NewHub(zap.NewNop())
		defer h.CloseAll()
		slow, slowID := connect(h)
		fast, fastID := connect(h)
		h.TrackBars(slowID, []string{"AAPL"})
		h.TrackBars(fastID, []string{"AAPL"})
		slow.received(t)
		fast.received(t)
		slow.block.Store(true)

		for i := range 60 {
			h.PublishBar(minute("AAPL", i, 200))
			time.Sleep(100 * time.Millisecond)
		}
		if code, reason, ok := slow.closedWith(); !ok || code != websocket.StatusPolicyViolation || reason != "slow_client" {
			t.Fatalf("slow client close = %v %q %v, want 1008 slow_client", code, reason, ok)
		}
		n := 0
		for _, m := range fast.received(t) {
			n += len(barKeys(m))
		}
		if n != 60 {
			t.Fatalf("fast client got %d candles, want all 60", n)
		}
	})
}
