package prices_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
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
