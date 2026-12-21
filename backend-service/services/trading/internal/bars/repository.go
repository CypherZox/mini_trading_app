package bars

//go:generate go tool mockgen -source=repository.go -destination=mocks/repository_mock.go -package=mocks

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	"go.uber.org/zap"
)

// Cache lifetimes and sizes (research R7).
const (
	barsTTL        = time.Hour
	assetTTL       = 24 * time.Hour
	notFoundTTL    = time.Hour // a symbol may be listed later
	maxBarsEntries = 500
	maxAssets      = 1000
)

// Repository reads instruments and bars from Alpaca, keeping results in memory.
type Repository interface {
	// Kind says what symbol is. An unknown symbol is Unknown with a nil error; an error means
	// Alpaca failed and nothing was kept (ErrUnavailable or *BusyError).
	Kind(ctx context.Context, symbol string) (Kind, error)
	// Before returns the most recent page plus one lookahead, in chronological order.
	Before(ctx context.Context, symbol string, kind Kind, res Resolution, before time.Time) ([]Bar, error)
	// Bars returns the bars starting in [w.From, w.To), oldest first. Unknown returns none
	// without asking Alpaca.
	Bars(ctx context.Context, symbol string, kind Kind, res Resolution, w Window) ([]Bar, error)
}

type repository struct {
	client alpaca.Client
	log    *zap.Logger

	mu       sync.Mutex
	assets   boundedCache[assetEntry]
	bars     boundedCache[[]Bar]
	inFlight map[string]*barsCall
}

type assetEntry struct {
	asset alpaca.Asset
	found bool
}

// barsCall is one upstream request that other callers with the same key wait for.
type barsCall struct {
	done chan struct{} // closed when bars and err are set
	bars []Bar
	err  error
}

func NewRepository(client alpaca.Client, log *zap.Logger) Repository {
	return &repository{
		client:   client,
		log:      log,
		assets:   newBoundedCache[assetEntry](maxAssets),
		bars:     newBoundedCache[[]Bar](maxBarsEntries),
		inFlight: map[string]*barsCall{},
	}
}

func (r *repository) Kind(ctx context.Context, symbol string) (Kind, error) {
	a, err := r.asset(ctx, symbol)
	if err != nil {
		return Unknown, err
	}
	if !a.found {
		return Unknown, nil
	}
	switch a.asset.Class {
	case alpaca.ClassUSEquity:
		return Stock, nil
	case alpaca.ClassCrypto:
		return Crypto, nil
	}
	return Unknown, nil
}

// asset returns the kept asset while fresh, else asks Alpaca; on failure an expired copy is
// better than nothing.
func (r *repository) asset(ctx context.Context, symbol string) (assetEntry, error) {
	r.mu.Lock()
	kept, fetched, ok := r.assets.get(symbol)
	r.mu.Unlock()
	ttl := assetTTL
	if ok && !kept.found {
		ttl = notFoundTTL
	}
	if ok && time.Since(fetched) < ttl {
		return kept, nil
	}

	a, err := r.client.Asset(ctx, symbol)
	entry := assetEntry{asset: a, found: err == nil}
	if err != nil && !errors.Is(err, alpaca.ErrNotFound) {
		logUpstreamFailure(r.log, "asset", err, ok, zap.String("symbol", symbol))
		if ok {
			return kept, nil
		}
		return assetEntry{}, upstreamError(err)
	}
	r.mu.Lock()
	r.assets.put(symbol, entry, time.Now())
	r.mu.Unlock()
	return entry, nil
}

func (r *repository) Bars(ctx context.Context, symbol string, kind Kind, res Resolution, w Window) ([]Bar, error) {
	if kind == Unknown {
		return nil, nil
	}
	key := symbol + "|" + string(res) + "|" + strconv.FormatInt(w.From.Unix(), 10) + "|" + strconv.FormatInt(w.To.Unix(), 10)

	return r.cachedBars(ctx, key, symbol, res, func(ctx context.Context) ([]Bar, error) {
		return r.fetch(ctx, symbol, kind, res, w, false)
	})
}

// Before shares the period's lookahead with the first scroll request.
func (r *repository) Before(ctx context.Context, symbol string, kind Kind, res Resolution, before time.Time) ([]Bar, error) {
	key := symbol + "|" + string(res) + "|before|" + strconv.FormatInt(before.Unix(), 10)
	return r.cachedBars(ctx, key, symbol, res, func(ctx context.Context) ([]Bar, error) {
		return r.fetch(ctx, symbol, kind, res, Window{From: time.Unix(0, 0).UTC(), To: before}, true)
	})
}

func (r *repository) cachedBars(ctx context.Context, key, symbol string, res Resolution, load func(context.Context) ([]Bar, error)) ([]Bar, error) {
	r.mu.Lock()
	kept, fetched, ok := r.bars.get(key)
	if ok && time.Since(fetched) < barsTTL {
		r.mu.Unlock()
		return kept, nil
	}
	call, waiting := r.inFlight[key]
	if !waiting {
		call = &barsCall{done: make(chan struct{})}
		r.inFlight[key] = call
	}
	r.mu.Unlock()

	if !waiting {
		// The request is shared, so it must not stop because the first caller went away.
		call.bars, call.err = load(context.WithoutCancel(ctx))
		r.mu.Lock()
		if call.err == nil {
			r.bars.put(key, call.bars, time.Now())
		}
		delete(r.inFlight, key)
		r.mu.Unlock()
		close(call.done)
	} else {
		select {
		case <-call.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	if call.err != nil {
		logUpstreamFailure(r.log, "bars", call.err, ok, zap.String("symbol", symbol), zap.String("resolution", string(res)))
		if ok {
			return kept, nil
		}
		return nil, upstreamError(call.err)
	}
	return call.bars, nil
}

// fetch asks Alpaca for one window and keeps only the bars that start inside it.
func (r *repository) fetch(ctx context.Context, symbol string, kind Kind, res Resolution, w Window, backward bool) ([]Bar, error) {
	a, err := r.asset(ctx, symbol)
	if err != nil {
		return nil, err
	}
	var raw []alpaca.Bar
	switch {
	case backward:
		raw, err = r.client.BarsBefore(ctx, a.asset, string(res), w.To, historyPageSize+1)
	case kind == Crypto:
		raw, err = r.client.CryptoBars(ctx, a.asset, string(res), w.From, w.To)
	default:
		raw, err = r.client.StockBars(ctx, a.asset, string(res), w.From, w.To)
	}
	if !backward && errors.Is(err, alpaca.ErrPageLimit) {
		r.log.Warn("alpaca bars page limit reached; serving the bars read",
			zap.String("symbol", symbol), zap.String("resolution", string(res)), zap.Int("count", len(raw)))
		err = nil
	}
	if err != nil {
		return nil, err
	}

	out := make([]Bar, 0, len(raw))
	for _, b := range raw {
		if b.T.Before(w.From) || !b.T.Before(w.To) { // Alpaca's end is inclusive
			continue
		}
		out = append(out, Bar{Time: b.T, Open: b.O, High: b.H, Low: b.L, Close: b.C, Volume: b.V, TradeCount: b.N, VWAP: b.VW})
	}
	if backward {
		slices.Reverse(out)
	}
	r.log.Debug("upstream bars fetched", zap.String("symbol", symbol), zap.String("resolution", string(res)), zap.Int("count", len(out)))
	return out, nil
}

// boundedCache keeps at most max values; when full, the one added first goes. Expired values
// stay until pushed out, so an outage can still be answered. Not safe for concurrent use.
type boundedCache[V any] struct {
	max     int
	entries map[string]cacheEntry[V]
	order   []string // keys, oldest first
}

type cacheEntry[V any] struct {
	value   V
	fetched time.Time
}

func newBoundedCache[V any](max int) boundedCache[V] {
	return boundedCache[V]{max: max, entries: map[string]cacheEntry[V]{}}
}

func (c *boundedCache[V]) get(key string) (V, time.Time, bool) {
	e, ok := c.entries[key]
	return e.value, e.fetched, ok
}

func (c *boundedCache[V]) put(key string, v V, now time.Time) {
	if _, ok := c.entries[key]; !ok {
		c.order = append(c.order, key)
		if len(c.order) > c.max {
			delete(c.entries, c.order[0])
			c.order = c.order[1:]
		}
	}
	c.entries[key] = cacheEntry[V]{value: v, fetched: now}
}
