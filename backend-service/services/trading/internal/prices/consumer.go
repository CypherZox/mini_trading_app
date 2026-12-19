package prices

import (
	"context"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/consumer"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// upstreamConsumer runs the Alpaca stream and maps what it reads to service calls. It is the
// stream's handler: OnTrade and OnQuote run on the read loop and only update memory.
type upstreamConsumer struct {
	stream alpaca.Stream
	svc    Service
}

func NewUpstreamConsumer(stream alpaca.Stream, svc Service) consumer.Consumer {
	return &upstreamConsumer{stream: stream, svc: svc}
}

func (c *upstreamConsumer) Name() string { return "prices-upstream" }

func (c *upstreamConsumer) Run(ctx context.Context) error { return c.stream.Run(ctx, c) }

func (c *upstreamConsumer) OnTrade(symbol string, t alpaca.Trade) {
	c.svc.Apply(Trade{Symbol: symbol, Price: t.Price, Time: t.Timestamp, Source: SourceWS})
}

func (c *upstreamConsumer) OnQuote(symbol string, q alpaca.Quote) {
	c.svc.ApplyQuote(QuoteTick{Symbol: symbol, Bid: q.BidPrice, Ask: q.AskPrice, Time: q.Timestamp, Source: SourceWS})
}

func (c *upstreamConsumer) OnState(s alpaca.StreamState) {
	switch s {
	case alpaca.StreamConnected:
		c.svc.SetStatus(StatusLive)
	case alpaca.StreamReconnecting:
		c.svc.SetStatus(StatusReconnecting)
	case alpaca.StreamAuthFailed:
		c.svc.SetStatus(StatusUnavailable)
	}
}

func (c *upstreamConsumer) OnRejected(symbols []string, reason alpaca.RejectReason) {
	r := Rejection{Symbols: symbols, Reason: RejectInvalid}
	if reason == alpaca.RejectLimit {
		r.Reason = RejectLimit
	}
	c.svc.Reject(r)
}

// backfillTimeout bounds one snapshots call (research R7).
const backfillTimeout = 5 * time.Second

// backfillConsumer calls Service.Backfill every interval.
type backfillConsumer struct {
	svc      Service
	interval time.Duration
}

func NewBackfillConsumer(svc Service, interval time.Duration) consumer.Consumer {
	return &backfillConsumer{svc: svc, interval: interval}
}

func (c *backfillConsumer) Name() string { return "prices-backfill" }

func (c *backfillConsumer) Run(ctx context.Context) error {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			callCtx, cancel := context.WithTimeout(ctx, backfillTimeout)
			c.svc.Backfill(callCtx)
			cancel()
		}
	}
}

// statsInterval is how often the stream's activity is logged (research R13).
const statsInterval = time.Minute

// statsConsumer logs one line of counters a minute, so nothing is logged per tick.
type statsConsumer struct {
	svc Service
	hub Hub
	log *zap.Logger
}

func NewStatsConsumer(svc Service, hub Hub, log *zap.Logger) consumer.Consumer {
	return &statsConsumer{svc: svc, hub: hub, log: log}
}

func (c *statsConsumer) Name() string { return "prices-stats" }

func (c *statsConsumer) Run(ctx context.Context) error {
	ticker := time.NewTicker(statsInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			st := c.svc.TakeStats()
			c.log.Info("stream stats",
				zap.Int("trades", st.Trades),
				zap.Int("quotes", st.Quotes),
				zap.Int("dropped", st.Dropped),
				zap.Int("backfill_calls", st.BackfillCalls),
				zap.Int("backfill_symbols", st.BackfillSymbols),
				zap.Int("unavailable", st.Unavailable),
				zap.Int("upstream_symbols", st.UpstreamSymbols),
				zap.Int("clients", c.hub.Count()),
			)
		}
	}
}

// start runs the feature's background work. Fx stops hooks in reverse order, so the hub's
// hook, added last, runs first: client sockets close (1001) before the upstream stops.
func start(lc fx.Lifecycle, r consumer.Runner, stream alpaca.Stream, svc Service, hub Hub, c Config, log *zap.Logger) {
	r.Add(NewUpstreamConsumer(stream, svc))
	r.Add(NewBackfillConsumer(svc, c.BackfillInterval))
	r.Add(NewStatsConsumer(svc, hub, log))
	lc.Append(fx.Hook{OnStop: func(context.Context) error {
		hub.CloseAll()
		return nil
	}})
}
