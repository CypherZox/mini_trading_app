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
	stream  alpaca.Stream
	svc     Service
	newYork *time.Location // daily candles are keyed by New York midnight (feature 006 R3)
}

// The stream sends bars only to a handler that is an alpaca.BarHandler.
var _ alpaca.BarHandler = (*upstreamConsumer)(nil)

func NewUpstreamConsumer(stream alpaca.Stream, svc Service) consumer.Consumer {
	// The binary embeds time/tzdata, so this only fails in a broken build.
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic("prices: America/New_York time zone missing: " + err.Error())
	}
	return &upstreamConsumer{stream: stream, svc: svc, newYork: loc}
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

// OnBar maps a stream bar to a candle, values unchanged (FR-025). A daily bar's time becomes
// the start of its New York day, the history endpoint's 1Day key (R3).
func (c *upstreamConsumer) OnBar(symbol string, kind alpaca.BarKind, b alpaca.Bar) {
	bar := Bar{
		Symbol: symbol, Kind: BarMinute, Time: b.T,
		Open: b.O, High: b.H, Low: b.L, Close: b.C,
		Volume: int64(b.V), TradeCount: b.N, VWAP: b.VW,
		Revised: kind == alpaca.BarUpdated,
	}
	if kind == alpaca.BarDaily {
		y, m, d := b.T.In(c.newYork).Date()
		bar.Kind, bar.Time = BarDaily, time.Date(y, m, d, 0, 0, 0, 0, c.newYork).UTC()
	}
	c.svc.ApplyBar(bar)
}

// OnQuotesRejected is Alpaca refusing symbols' quotes; their trades are not affected.
func (c *upstreamConsumer) OnQuotesRejected(symbols []string, reason alpaca.RejectReason) {
	r := Rejection{Symbols: symbols, Reason: RejectInvalid, Channel: ChannelQuotes}
	if reason == alpaca.RejectLimit {
		r.Reason = RejectLimit
	}
	c.svc.Reject(r)
}

// OnBarsRejected is Alpaca refusing symbols' candles; their prices are not affected.
func (c *upstreamConsumer) OnBarsRejected(symbols []string, reason alpaca.RejectReason) {
	r := Rejection{Symbols: symbols, Reason: RejectInvalid, Channel: ChannelBars}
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
				zap.Int("polled_symbols", st.Polled),
				zap.Int("quotes_symbols", st.QuotesSymbols),
				zap.Int("bars", st.Bars),
				zap.Int("bars_symbols", st.BarsSymbols),
				zap.Int("subscriptions", st.Subscriptions),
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
