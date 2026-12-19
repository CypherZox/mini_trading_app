package migrations_test

import (
	"context"
	"testing"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/postgres"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/postgres/pgtest"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/migrations"
	"github.com/jackc/pgx/v5"
)

var tables = []string{"users", "watchlist_items", "refresh_tokens"}

func TestMigrationsUpDownUp(t *testing.T) {
	dbURL := pgtest.NewSchema(t)
	ctx := context.Background()

	m, err := postgres.NewMigrator(dbURL, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	assertTables(t, ctx, dbURL, true)

	if err := m.Down(); err != nil {
		t.Fatalf("down: %v", err)
	}
	assertTables(t, ctx, dbURL, false)

	if err := m.Up(); err != nil {
		t.Fatalf("up again: %v", err)
	}
	assertTables(t, ctx, dbURL, true)

	if v, dirty, err := m.Version(); err != nil || dirty || v != 3 {
		t.Fatalf("version = %d, dirty = %v, err = %v; want 3, false, nil", v, dirty, err)
	}
}

func assertTables(t *testing.T, ctx context.Context, dbURL string, want bool) {
	t.Helper()
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	for _, table := range tables {
		var exists bool
		if err := conn.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists != want {
			t.Errorf("table %s exists = %v, want %v", table, exists, want)
		}
	}
}
