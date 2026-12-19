package instruments

//go:generate go tool mockgen -source=repository.go -destination=mocks/repository.go -package=mocks

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	"go.uber.org/zap"
)

// rankingTTL keeps us well under Alpaca's 200 calls a minute, shared by every request.
const rankingTTL = 60 * time.Second

type RankingRepository interface {
	MostActive(ctx context.Context) (Ranking, error)
}

type rankingRepository struct {
	client alpaca.Client
	log    *zap.Logger
	now    func() time.Time

	// mu is held across the upstream call, so requests that miss the cache together
	// wait for one fetch instead of each making their own.
	mu        sync.Mutex
	cached    *Ranking
	fetchedAt time.Time
}

func NewRankingRepository(client alpaca.Client, log *zap.Logger) RankingRepository {
	return newRankingRepository(client, log, time.Now)
}

func newRankingRepository(client alpaca.Client, log *zap.Logger, now func() time.Time) *rankingRepository {
	return &rankingRepository{client: client, log: log, now: now}
}

func (r *rankingRepository) MostActive(ctx context.Context) (Ranking, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.cached != nil && r.now().Sub(r.fetchedAt) < rankingTTL {
		return *r.cached, nil
	}

	res, err := r.client.MostActives(ctx, "volume", HomeListSize)
	if err != nil {
		if r.cached != nil {
			// An old ranking beats none. Its age stays visible through Ranking.AsOf.
			r.log.Warn("most actives refresh failed, serving cached ranking",
				append(upstreamFields(err), zap.Duration("cache_age", r.now().Sub(r.fetchedAt)))...)
			return *r.cached, nil
		}
		r.log.Warn("most actives fetch failed, no cached ranking", upstreamFields(err)...)
		return Ranking{}, fmt.Errorf("fetch most actives: %w", err)
	}

	ranking := toRanking(res)
	r.cached = &ranking
	r.fetchedAt = r.now()
	return ranking, nil
}

// upstreamFields describes a failed call without its message, which could echo request details.
func upstreamFields(err error) []zap.Field {
	var apiErr *alpaca.APIError
	if errors.As(err, &apiErr) {
		return []zap.Field{zap.Int("upstream_status", apiErr.Status), zap.String("upstream_code", apiErr.Code)}
	}
	return []zap.Field{zap.String("error_type", fmt.Sprintf("%T", errors.Unwrap(err)))}
}

// toRanking keeps Alpaca's types inside this file.
func toRanking(res alpaca.MostActivesResponse) Ranking {
	entries := make([]RankEntry, len(res.MostActives))
	for i, m := range res.MostActives {
		entries[i] = RankEntry{Symbol: m.Symbol, Volume: m.Volume, TradeCount: m.TradeCount}
	}
	return Ranking{AsOf: res.LastUpdated, Entries: entries}
}
