// Package postgres owns the connection pool and schema migrations. It knows nothing about
// any feature: the migration files are passed in.
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
)

type Config struct {
	URL string // never logged: it may contain a password
}

// NewPool creates the pool and ties it to the app's lifecycle. A database that can't be
// reached stops startup instead of failing on the first request.
func NewPool(lc fx.Lifecycle, cfg Config) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(context.Background(), cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse config: %w", err)
	}
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if err := pool.Ping(ctx); err != nil {
				return fmt.Errorf("postgres: ping: %w", err)
			}
			return nil
		},
		OnStop: func(context.Context) error {
			pool.Close()
			return nil
		},
	})
	return pool, nil
}
