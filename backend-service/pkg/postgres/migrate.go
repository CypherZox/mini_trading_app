package postgres

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the pgx5:// driver
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// Migrate applies every pending up migration in migrations (files named NNNNNN_name.up.sql).
// A database left dirty by a failed migration is reported with its version and not touched.
func Migrate(ctx context.Context, databaseURL string, migrations fs.FS) error {
	m, err := NewMigrator(databaseURL, migrations)
	if err != nil {
		return err
	}
	defer m.Close()

	// golang-migrate has no context support; GracefulStop is how it is cancelled.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			m.GracefulStop <- true
		case <-done:
		}
	}()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		var dirty migrate.ErrDirty
		if errors.As(err, &dirty) {
			return fmt.Errorf("postgres: migration %d failed earlier and left the database dirty; fix it by hand, then force the version", dirty.Version)
		}
		return fmt.Errorf("postgres: migrate up: %w", err)
	}
	return nil
}

// NewMigrator returns a golang-migrate instance for up and down runs. The caller closes it.
func NewMigrator(databaseURL string, migrations fs.FS) (*migrate.Migrate, error) {
	src, err := iofs.New(migrations, ".")
	if err != nil {
		return nil, fmt.Errorf("postgres: read migrations: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, pgx5URL(databaseURL))
	if err != nil {
		// pgx's connection errors name the host and user, never the password.
		return nil, fmt.Errorf("postgres: open migrator: %w", err)
	}
	return m, nil
}

// pgx5URL switches a postgres:// URL to the scheme golang-migrate's pgx v5 driver registers.
func pgx5URL(u string) string {
	for _, prefix := range []string{"postgres://", "postgresql://"} {
		if rest, ok := strings.CutPrefix(u, prefix); ok {
			return "pgx5://" + rest
		}
	}
	return u
}
