package instruments

//go:generate go tool mockgen -source=service.go -destination=mocks/service.go -package=mocks

import (
	"context"
	"fmt"
)

// WatchlistReader is what this feature needs from the watchlist feature (003). It is
// declared here, by the consumer, so instruments doesn't depend on watchlist's internals.
type WatchlistReader interface {
	// Symbols returns the user's watchlist, newest added first, at most HomeListSize symbols.
	Symbols(ctx context.Context, userID string) ([]string, error)
}

type Service interface {
	HomeList(ctx context.Context, userID string) (List, error)
}

type service struct {
	watchlist WatchlistReader
	rankings  RankingRepository
}

func NewService(watchlist WatchlistReader, rankings RankingRepository) Service {
	return &service{watchlist: watchlist, rankings: rankings}
}

func (s *service) HomeList(ctx context.Context, userID string) (List, error) {
	symbols, err := s.watchlist.Symbols(ctx, userID)
	if err != nil {
		// Without the watchlist the list would hide the user's own symbols, so fail instead.
		return List{}, fmt.Errorf("read watchlist: %w", err)
	}

	if len(symbols) >= HomeListSize {
		return watchlistOnly(symbols[:HomeListSize]), nil
	}

	ranking, err := s.rankings.MostActive(ctx)
	if err != nil {
		// The user's own symbols still show; the client can say the ranking is missing.
		list := watchlistOnly(symbols)
		list.Warnings = []string{WarningMostActiveUnavailable}
		return list, nil
	}
	return merge(symbols, ranking, HomeListSize), nil
}

// watchlistOnly is the list when the ranking isn't used.
func watchlistOnly(symbols []string) List {
	items := make([]Item, len(symbols))
	for i, s := range symbols {
		items[i] = Item{Symbol: s, Section: SectionWatchlist}
	}
	return List{Items: items}
}

// merge builds the home list: the watchlist in its given order, then ranked symbols not
// already in it, until size items. Watchlist symbols that are ranked keep their stats.
func merge(watchlist []string, ranking Ranking, size int) List {
	stats := make(map[string]MostActive, len(ranking.Entries))
	for i, e := range ranking.Entries {
		stats[e.Symbol] = MostActive{Rank: i + 1, Volume: e.Volume, TradeCount: e.TradeCount}
	}

	items := make([]Item, 0, size)
	taken := make(map[string]bool, size)
	for _, s := range watchlist {
		if len(items) == size {
			break
		}
		items = append(items, Item{Symbol: s, Section: SectionWatchlist, MostActive: statsFor(stats, s)})
		taken[s] = true
	}
	for _, e := range ranking.Entries {
		if len(items) == size {
			break
		}
		if taken[e.Symbol] {
			continue
		}
		items = append(items, Item{Symbol: e.Symbol, Section: SectionMostActive, MostActive: statsFor(stats, e.Symbol)})
		taken[e.Symbol] = true
	}

	asOf := ranking.AsOf
	return List{Items: items, MostActiveAsOf: &asOf}
}

func statsFor(stats map[string]MostActive, symbol string) *MostActive {
	s, ok := stats[symbol]
	if !ok {
		return nil
	}
	return &s
}
