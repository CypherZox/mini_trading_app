package prices_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca/alpacatest"
	alpacamocks "github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca/mocks"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices/mocks"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// runUpstream runs the upstream consumer with a stream whose Run calls drive(h), then returns.
func runUpstream(t *testing.T, svc *mocks.MockService, drive func(h alpaca.StreamHandler)) error {
	t.Helper()
	stream := alpacamocks.NewMockStream(gomock.NewController(t))
	stream.EXPECT().Run(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, h alpaca.StreamHandler) error {
		drive(h)
		return context.Canceled
	})
	return prices.NewUpstreamConsumer(stream, svc).Run(context.Background())
}

// Research R5, dtos.md §4: stream trades and quotes reach the service as domain ticks from ws.
func TestUpstream_TicksReachService(t *testing.T) {
	svc := mocks.NewMockService(gomock.NewController(t))
	gomock.InOrder(
		svc.EXPECT().Apply(prices.Trade{Symbol: "AAPL", Price: 101.5, Time: t0, Source: prices.SourceWS}),
		svc.EXPECT().ApplyQuote(prices.QuoteTick{Symbol: "MSFT", Bid: 400, Ask: 0, Time: at(1), Source: prices.SourceWS}),
	)

	err := runUpstream(t, svc, func(h alpaca.StreamHandler) {
		h.OnTrade("AAPL", alpaca.Trade{Price: 101.5, Timestamp: t0, Size: 3})
		h.OnQuote("MSFT", alpaca.Quote{BidPrice: 400, AskPrice: 0, Timestamp: at(1)})
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run = %v, want the stream's error", err)
	}
}

// Story 3, research R4: stream states become client statuses.
func TestUpstream_StateBecomesStatus(t *testing.T) {
	svc := mocks.NewMockService(gomock.NewController(t))
	gomock.InOrder(
		svc.EXPECT().SetStatus(prices.StatusLive),
		svc.EXPECT().SetStatus(prices.StatusReconnecting),
		svc.EXPECT().SetStatus(prices.StatusUnavailable),
	)
	_ = runUpstream(t, svc, func(h alpaca.StreamHandler) {
		h.OnState(alpaca.StreamConnected)
		h.OnState(alpaca.StreamReconnecting)
		h.OnState(alpaca.StreamAuthFailed)
	})
}

// FR-008, FR-018: upstream rejections reach the service with their reason.
func TestUpstream_RejectionsReachService(t *testing.T) {
	svc := mocks.NewMockService(gomock.NewController(t))
	gomock.InOrder(
		svc.EXPECT().Reject(prices.Rejection{Symbols: []string{"MSFT"}, Reason: prices.RejectLimit}),
		svc.EXPECT().Reject(prices.Rejection{Symbols: []string{"ZZZZ"}, Reason: prices.RejectInvalid}),
	)
	_ = runUpstream(t, svc, func(h alpaca.StreamHandler) {
		h.OnRejected([]string{"MSFT"}, alpaca.RejectLimit)
		h.OnRejected([]string{"ZZZZ"}, alpaca.RejectInvalid)
	})
}

// FR-014, research R7: Backfill runs every interval, each call bounded to 5 s, until stopped.
func TestBackfillConsumer_Ticks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := mocks.NewMockService(gomock.NewController(t))
		start := time.Now()
		var calls []time.Duration
		svc.EXPECT().Backfill(gomock.Any()).Times(3).Do(func(ctx context.Context) {
			calls = append(calls, time.Since(start))
			if dl, ok := ctx.Deadline(); !ok || dl.Sub(time.Now()) != 5*time.Second {
				t.Errorf("call deadline = %v (set %v), want 5s from now", dl.Sub(time.Now()), ok)
			}
		})

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error)
		go func() { done <- prices.NewBackfillConsumer(svc, 2*time.Second).Run(ctx) }()
		time.Sleep(7 * time.Second)
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Run = %v, want context.Canceled", err)
		}
		if want := []time.Duration{2 * time.Second, 4 * time.Second, 6 * time.Second}; !slices.Equal(calls, want) {
			t.Errorf("calls at %v, want %v", calls, want)
		}
	})
}

// Research R13, constitution VI: one info line a minute with the counters.
func TestStatsConsumer_LogsEveryMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctrl := gomock.NewController(t)
		svc, hub := mocks.NewMockService(ctrl), mocks.NewMockHub(ctrl)
		svc.EXPECT().TakeStats().Times(2).Return(prices.Stats{
			Trades: 120, Quotes: 300, Dropped: 2, BackfillCalls: 3, BackfillSymbols: 7, Unavailable: 1, UpstreamSymbols: 5,
		})
		hub.EXPECT().Count().Times(2).Return(4)
		core, logs := observer.New(zapcore.DebugLevel)

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error)
		go func() { done <- prices.NewStatsConsumer(svc, hub, zap.New(core)).Run(ctx) }()
		time.Sleep(59 * time.Second)
		synctest.Wait()
		if n := logs.Len(); n != 0 {
			t.Fatalf("%d lines before a minute, want 0", n)
		}
		time.Sleep(61 * time.Second) // two minutes in
		cancel()
		<-done

		lines := logs.All()
		if len(lines) != 2 {
			t.Fatalf("%d lines in two minutes, want 2", len(lines))
		}
		fields := lines[0].ContextMap()
		want := map[string]int64{
			"trades": 120, "quotes": 300, "dropped": 2, "backfill_calls": 3, "backfill_symbols": 7,
			"unavailable": 1, "upstream_symbols": 5, "clients": 4,
		}
		for k, v := range want {
			if fields[k] != v {
				t.Errorf("%s = %v, want %d", k, fields[k], v)
			}
		}
		if lines[0].Level != zapcore.InfoLevel {
			t.Errorf("level = %v, want info", lines[0].Level)
		}
	})
}

// --- Feature 006: the bars group. ---

// barsRejecter is the part of alpaca.BarHandler the upstream consumer has by Phase 3.
type barsRejecter interface {
	OnBarsRejected(symbols []string, reason alpaca.RejectReason)
}

// FR-015, research R5: Alpaca refusing candles reaches the service on the bars channel.
func TestUpstream_BarsRejectionsReachService(t *testing.T) {
	svc := mocks.NewMockService(gomock.NewController(t))
	gomock.InOrder(
		svc.EXPECT().Reject(prices.Rejection{Symbols: []string{"NVDA"}, Reason: prices.RejectLimit, Channel: prices.ChannelBars}),
		svc.EXPECT().Reject(prices.Rejection{Symbols: []string{"ZZZZ"}, Reason: prices.RejectInvalid, Channel: prices.ChannelBars}),
	)
	_ = runUpstream(t, svc, func(h alpaca.StreamHandler) {
		r, ok := h.(barsRejecter)
		if !ok {
			t.Fatal("the upstream consumer doesn't take bars rejections")
		}
		r.OnBarsRejected([]string{"NVDA"}, alpaca.RejectLimit)
		r.OnBarsRejected([]string{"ZZZZ"}, alpaca.RejectInvalid)
	})
}

// FR-004, spec edge case: with the real stream client and the fake Alpaca, a client's prices
// and candles are both subscribed again after a reconnect, and both released when it leaves.
func TestUpstream_ReconnectRestoresBothGroups(t *testing.T) {
	fake := alpacatest.NewStream(t)
	stream := alpaca.NewStream(alpaca.Config{StreamURL: fake.URL(), APIKey: "key-id", SecretKey: "secret"}, zap.NewNop())
	hub := prices.NewHub(zap.NewNop())
	t.Cleanup(hub.CloseAll)
	svc := prices.NewService(prices.NewRepository(nil, stream), hub, zap.NewNop())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- prices.NewUpstreamConsumer(stream, svc).Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Run = %v, want context.Canceled", err)
		}
	})

	svc.Subscribe(1, []string{"AAPL"})
	svc.SubscribeBars(1, []string{"TSLA"})
	wantSubscribes := func() {
		t.Helper()
		if a := fake.Next(t); a.Action != "auth" {
			t.Fatalf("got %+v, want auth", a)
		}
		if a := fake.Next(t); a.Action != "subscribe" || !slices.Equal(a.Trades, []string{"AAPL"}) || len(a.Bars) != 0 {
			t.Fatalf("got %+v, want AAPL's prices", a)
		}
		if a := fake.Next(t); a.Action != "subscribe" || !slices.Equal(a.Bars, []string{"TSLA"}) || len(a.Trades) != 0 {
			t.Fatalf("got %+v, want TSLA's candles", a)
		}
	}
	wantSubscribes()
	fake.Drop()
	wantSubscribes()

	svc.Drop(1)
	if a := fake.Next(t); a.Action != "unsubscribe" || !slices.Equal(a.Trades, []string{"AAPL"}) {
		t.Fatalf("got %+v, want AAPL's prices released", a)
	}
	if a := fake.Next(t); a.Action != "unsubscribe" || !slices.Equal(a.Bars, []string{"TSLA"}) {
		t.Fatalf("got %+v, want TSLA's candles released", a)
	}
}

// FR-020, FR-021, FR-025, research R3: stream bars become candles with every value unchanged;
// a correction is a revised minute; a daily candle's time is New York midnight of its day,
// on both sides of a daylight-saving change.
func TestUpstream_BarsBecomeCandles(t *testing.T) {
	svc := mocks.NewMockService(gomock.NewController(t))
	utc := func(s string) time.Time { tm, _ := time.Parse(time.RFC3339, s); return tm }
	b := func(tm string) alpaca.Bar {
		return alpaca.Bar{T: utc(tm), O: 200.1, H: 200.9, L: 199.8, C: 200.4, V: 1520, N: 42, VW: 200.35}
	}
	want := func(kind prices.BarKind, tm string, revised bool) prices.Bar {
		return prices.Bar{Symbol: "AAPL", Kind: kind, Time: utc(tm), Open: 200.1, High: 200.9, Low: 199.8, Close: 200.4,
			Volume: 1520, TradeCount: 42, VWAP: 200.35, Revised: revised}
	}
	gomock.InOrder(
		svc.EXPECT().ApplyBar(want(prices.BarMinute, "2026-12-18T15:30:00Z", false)),
		svc.EXPECT().ApplyBar(want(prices.BarMinute, "2026-12-18T15:30:00Z", true)),
		svc.EXPECT().ApplyBar(want(prices.BarDaily, "2026-03-06T05:00:00Z", false)), // EST
		svc.EXPECT().ApplyBar(want(prices.BarDaily, "2026-03-09T04:00:00Z", false)), // EDT
		svc.EXPECT().ApplyBar(want(prices.BarDaily, "2026-11-01T04:00:00Z", false)), // the day DST ends
		svc.EXPECT().ApplyBar(want(prices.BarDaily, "2026-11-02T05:00:00Z", false)),
	)
	_ = runUpstream(t, svc, func(h alpaca.StreamHandler) {
		bh, ok := h.(alpaca.BarHandler)
		if !ok {
			t.Fatal("the upstream consumer isn't an alpaca.BarHandler")
		}
		bh.OnBar("AAPL", alpaca.BarMinute, b("2026-12-18T15:30:00Z"))
		bh.OnBar("AAPL", alpaca.BarUpdated, b("2026-12-18T15:30:00Z"))
		bh.OnBar("AAPL", alpaca.BarDaily, b("2026-03-06T05:00:00Z"))
		bh.OnBar("AAPL", alpaca.BarDaily, b("2026-03-09T13:30:00Z"))
		bh.OnBar("AAPL", alpaca.BarDaily, b("2026-11-01T04:00:00Z"))
		bh.OnBar("AAPL", alpaca.BarDaily, b("2026-11-02T20:59:00Z"))
	})
}

// Research R10, constitution VI: the stats line has the candle counters; no line per candle.
func TestStatsConsumer_LogsCandleCounters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctrl := gomock.NewController(t)
		svc, hub := mocks.NewMockService(ctrl), mocks.NewMockHub(ctrl)
		svc.EXPECT().TakeStats().Return(prices.Stats{Bars: 61, BarsSymbols: 1, Subscriptions: 29})
		hub.EXPECT().Count().Return(2)
		core, logs := observer.New(zapcore.DebugLevel)

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error)
		go func() { done <- prices.NewStatsConsumer(svc, hub, zap.New(core)).Run(ctx) }()
		time.Sleep(time.Minute)
		synctest.Wait()
		cancel()
		<-done

		lines := logs.All()
		if len(lines) != 1 {
			t.Fatalf("%d lines, want 1", len(lines))
		}
		fields := lines[0].ContextMap()
		for k, v := range map[string]int64{"bars": 61, "bars_symbols": 1, "subscriptions": 29} {
			if fields[k] != v {
				t.Errorf("%s = %v, want %d", k, fields[k], v)
			}
		}
	})
}

// Owner decision 2026-12-20: Alpaca refusing quotes reaches the service on the quotes channel.
func TestUpstream_QuotesRejectionsReachService(t *testing.T) {
	svc := mocks.NewMockService(gomock.NewController(t))
	svc.EXPECT().Reject(prices.Rejection{Symbols: []string{"AAPL"}, Reason: prices.RejectLimit, Channel: prices.ChannelQuotes})
	_ = runUpstream(t, svc, func(h alpaca.StreamHandler) {
		h.OnQuotesRejected([]string{"AAPL"}, alpaca.RejectLimit)
	})
}

// Owner decision 2026-12-20, constitution VI: the stats line counts polled and quotes symbols.
func TestStatsConsumer_LogsPolledAndQuotes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctrl := gomock.NewController(t)
		svc, hub := mocks.NewMockService(ctrl), mocks.NewMockHub(ctrl)
		svc.EXPECT().TakeStats().Return(prices.Stats{Polled: 4, QuotesSymbols: 1, UpstreamSymbols: 26})
		hub.EXPECT().Count().Return(3)
		core, logs := observer.New(zapcore.DebugLevel)

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error)
		go func() { done <- prices.NewStatsConsumer(svc, hub, zap.New(core)).Run(ctx) }()
		time.Sleep(time.Minute)
		synctest.Wait()
		cancel()
		<-done

		lines := logs.All()
		if len(lines) != 1 {
			t.Fatalf("%d lines, want 1", len(lines))
		}
		fields := lines[0].ContextMap()
		for k, v := range map[string]int64{"polled_symbols": 4, "quotes_symbols": 1, "upstream_symbols": 26} {
			if fields[k] != v {
				t.Errorf("%s = %v, want %d", k, fields[k], v)
			}
		}
	})
}
