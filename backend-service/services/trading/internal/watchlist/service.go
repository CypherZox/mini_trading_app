package watchlist

//go:generate go tool mockgen -source=service.go -destination=mocks/service_mock.go -package=mocks

import (
	"context"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/symbol"
)

// Service holds the watchlist's rules. Every method takes the user from the verified token.
type Service interface {
	// List returns the user's watchlist, newest added first.
	List(ctx context.Context, userID string) ([]Item, error)
	// Add saves a symbol and returns the list after it. Errors: ErrInvalidSymbol,
	// ErrWatchlistFull, ErrUserNotFound.
	Add(ctx context.Context, userID, symbol string) ([]Item, error)
	// Remove deletes a symbol and returns the list after it. Error: ErrInvalidSymbol.
	Remove(ctx context.Context, userID, symbol string) ([]Item, error)
	// Symbols returns the user's symbols, newest first, at most MaxItems. It satisfies
	// instruments.WatchlistReader for the home list (feature 002).
	Symbols(ctx context.Context, userID string) ([]string, error)
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) List(ctx context.Context, userID string) ([]Item, error) {
	return s.repo.List(ctx, userID)
}

func (s *service) Add(ctx context.Context, userID, raw string) ([]Item, error) {
	sym, err := symbol.Normalize(raw)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Add(ctx, userID, sym, MaxItems); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, userID)
}

func (s *service) Remove(ctx context.Context, userID, raw string) ([]Item, error) {
	sym, err := symbol.Normalize(raw)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Remove(ctx, userID, sym); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, userID)
}

func (s *service) Symbols(ctx context.Context, userID string) ([]string, error) {
	items, err := s.repo.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	items = items[:min(len(items), MaxItems)]
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Symbol
	}
	return out, nil
}
