package watchlist

//go:generate go tool mockgen -source=repository.go -destination=mocks/repository_mock.go -package=mocks

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository runs the watchlist's SQL. Every query is scoped to one user.
type Repository interface {
	// List returns the user's items, newest added first.
	List(ctx context.Context, userID string) ([]Item, error)
	// Add saves symbol unless it is new and max are already saved (ErrWatchlistFull).
	// Adding a saved symbol changes nothing. ErrUserNotFound if the user row is gone.
	Add(ctx context.Context, userID, symbol string, max int) error
	// Remove deletes symbol; removing one that isn't saved changes nothing.
	Remove(ctx context.Context, userID, symbol string) error
}

type repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{pool: pool}
}

func (r *repository) List(ctx context.Context, userID string) ([]Item, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT symbol, created_at FROM watchlist_items
		 WHERE user_id = $1::uuid
		 ORDER BY created_at DESC, symbol ASC`,
		userID)
	if err != nil {
		return nil, fmt.Errorf("list watchlist: %w", err)
	}
	defer rows.Close()

	var items []Item
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.Symbol, &it.AddedAt); err != nil {
			return nil, fmt.Errorf("list watchlist: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list watchlist: %w", err)
	}
	return items, nil
}

func (r *repository) Add(ctx context.Context, userID, symbol string, max int) error {
	return pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		// Concurrent adds for one user wait here, so the count below is never stale. NO KEY
		// UPDATE doesn't block foreign-key inserts that reference this user (research R1).
		var one int
		err := tx.QueryRow(ctx, "SELECT 1 FROM users WHERE id = $1::uuid FOR NO KEY UPDATE", userID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUserNotFound
		}
		if err != nil {
			return fmt.Errorf("lock user: %w", err)
		}

		var (
			count   int
			present bool
		)
		if err := tx.QueryRow(ctx,
			`SELECT count(*), coalesce(bool_or(symbol = $2), false)
			 FROM watchlist_items WHERE user_id = $1::uuid`,
			userID, symbol,
		).Scan(&count, &present); err != nil {
			return fmt.Errorf("count watchlist: %w", err)
		}
		if !present && count >= max {
			return ErrWatchlistFull
		}

		if _, err := tx.Exec(ctx,
			`INSERT INTO watchlist_items (user_id, symbol) VALUES ($1::uuid, $2)
			 ON CONFLICT (user_id, symbol) DO NOTHING`,
			userID, symbol,
		); err != nil {
			return fmt.Errorf("add to watchlist: %w", err)
		}
		return nil
	})
}

func (r *repository) Remove(ctx context.Context, userID, symbol string) error {
	if _, err := r.pool.Exec(ctx,
		"DELETE FROM watchlist_items WHERE user_id = $1::uuid AND symbol = $2", userID, symbol,
	); err != nil {
		return fmt.Errorf("remove from watchlist: %w", err)
	}
	return nil
}
