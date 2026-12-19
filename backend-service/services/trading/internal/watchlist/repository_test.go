package watchlist

// Postgres tests. They skip unless TEST_DATABASE_URL is set; run them with `make test-db`.
// Each test has its own schema. Rows used for ordering get explicit created_at values,
// because separate transactions can share the same now() (research R10).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/postgres/pgtest"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newTestRepo(t *testing.T) (Repository, *pgxpool.Pool) {
	t.Helper()
	pool := pgtest.New(t, migrations.FS)
	return NewRepository(pool), pool
}

func newUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), "INSERT INTO users DEFAULT VALUES RETURNING id::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertItem(t *testing.T, pool *pgxpool.Pool, userID, symbol string, addedAt time.Time) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		"INSERT INTO watchlist_items (user_id, symbol, created_at) VALUES ($1::uuid, $2, $3)",
		userID, symbol, addedAt); err != nil {
		t.Fatal(err)
	}
}

func symbolsOf(items []Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Symbol
	}
	return out
}

func list(t *testing.T, repo Repository, userID string) []Item {
	t.Helper()
	items, err := repo.List(context.Background(), userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	return items
}

// FR-001: newest added first; equal times fall back to symbol order.
func TestListNewestFirst(t *testing.T) {
	repo, pool := newTestRepo(t)
	user := newUser(t, pool)
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	insertItem(t, pool, user, "AAPL", base)
	insertItem(t, pool, user, "TSLA", base.Add(2*time.Minute))
	insertItem(t, pool, user, "MSFT", base.Add(time.Minute))
	insertItem(t, pool, user, "AMZN", base.Add(time.Minute))

	items := list(t, repo, user)

	if got, want := symbolsOf(items), []string{"TSLA", "AMZN", "MSFT", "AAPL"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if !items[0].AddedAt.Equal(base.Add(2 * time.Minute)) {
		t.Errorf("AddedAt = %v, want %v", items[0].AddedAt, base.Add(2*time.Minute))
	}
}

// FR-002
func TestListEmpty(t *testing.T) {
	repo, pool := newTestRepo(t)
	if items := list(t, repo, newUser(t, pool)); len(items) != 0 {
		t.Fatalf("items = %v, want none", items)
	}
}

// FR-052, SC-005: each user sees only their own rows.
func TestListOnlyOwnRows(t *testing.T) {
	repo, pool := newTestRepo(t)
	alice, bob := newUser(t, pool), newUser(t, pool)
	now := time.Now()
	insertItem(t, pool, alice, "AAPL", now)
	insertItem(t, pool, bob, "MSFT", now)

	if got := symbolsOf(list(t, repo, alice)); !slices.Equal(got, []string{"AAPL"}) {
		t.Errorf("alice sees %v, want [AAPL]", got)
	}
	if got := symbolsOf(list(t, repo, bob)); !slices.Equal(got, []string{"MSFT"}) {
		t.Errorf("bob sees %v, want [MSFT]", got)
	}
}

func add(t *testing.T, repo Repository, userID, symbol string) {
	t.Helper()
	if err := repo.Add(context.Background(), userID, symbol, MaxItems); err != nil {
		t.Fatalf("Add(%s): %v", symbol, err)
	}
}

// fill adds n distinct symbols S0..S(n-1).
func fill(t *testing.T, repo Repository, userID string, n int) {
	t.Helper()
	for i := range n {
		add(t, repo, userID, fmt.Sprintf("S%d", i))
	}
}

// FR-011: adding twice keeps one row and its first time.
func TestAddIsIdempotentAndKeepsAddedAt(t *testing.T) {
	repo, pool := newTestRepo(t)
	user := newUser(t, pool)
	add(t, repo, user, "AAPL")
	first := list(t, repo, user)

	add(t, repo, user, "AAPL")
	again := list(t, repo, user)

	if len(again) != 1 || again[0].Symbol != "AAPL" || !again[0].AddedAt.Equal(first[0].AddedAt) {
		t.Fatalf("after re-add: %v, want one AAPL added at %v", again, first[0].AddedAt)
	}
}

// FR-012: a new 25th symbol is refused and nothing changes.
func TestAddRefusesNewSymbolWhenFull(t *testing.T) {
	repo, pool := newTestRepo(t)
	user := newUser(t, pool)
	fill(t, repo, user, MaxItems)

	err := repo.Add(context.Background(), user, "TSLA", MaxItems)

	if !errors.Is(err, ErrWatchlistFull) {
		t.Fatalf("err = %v, want ErrWatchlistFull", err)
	}
	if n := len(list(t, repo, user)); n != MaxItems {
		t.Fatalf("items = %d, want %d", n, MaxItems)
	}
}

// FR-013: re-adding a saved symbol to a full watchlist succeeds.
func TestAddExistingSymbolWhenFullSucceeds(t *testing.T) {
	repo, pool := newTestRepo(t)
	user := newUser(t, pool)
	fill(t, repo, user, MaxItems)

	if err := repo.Add(context.Background(), user, "S3", MaxItems); err != nil {
		t.Fatalf("re-add at the limit: %v", err)
	}
	if n := len(list(t, repo, user)); n != MaxItems {
		t.Fatalf("items = %d, want %d", n, MaxItems)
	}
}

// FR-014, SC-001: concurrent adds never pass the limit.
func TestConcurrentAddsNeverExceedLimit(t *testing.T) {
	repo, pool := newTestRepo(t)
	user := newUser(t, pool)
	const n = MaxItems + 1

	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = repo.Add(context.Background(), user, fmt.Sprintf("C%d", i), MaxItems)
		})
	}
	close(start)
	wg.Wait()

	full := 0
	for i, err := range errs {
		switch {
		case err == nil:
		case errors.Is(err, ErrWatchlistFull):
			full++
		default:
			t.Fatalf("add %d: %v", i, err)
		}
	}
	var rows int
	if err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM watchlist_items WHERE user_id = $1::uuid", user).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != MaxItems || full != 1 {
		t.Fatalf("rows = %d, refused as full = %d; want %d and 1", rows, full, MaxItems)
	}
}

// FR-052: one user's full watchlist doesn't affect another's.
func TestAddIsPerUser(t *testing.T) {
	repo, pool := newTestRepo(t)
	alice, bob := newUser(t, pool), newUser(t, pool)
	fill(t, repo, bob, MaxItems)

	add(t, repo, alice, "AAPL")

	if got := symbolsOf(list(t, repo, alice)); !slices.Equal(got, []string{"AAPL"}) {
		t.Errorf("alice = %v, want [AAPL]", got)
	}
	if slices.Contains(symbolsOf(list(t, repo, bob)), "AAPL") {
		t.Error("alice's add appears in bob's watchlist")
	}
}

// Research R8: a valid token whose user row is gone.
func TestAddForMissingUser(t *testing.T) {
	repo, _ := newTestRepo(t)

	err := repo.Add(context.Background(), "11111111-2222-4333-8444-555555555555", "AAPL", MaxItems)

	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("err = %v, want ErrUserNotFound", err)
	}
}

func remove(t *testing.T, repo Repository, userID, symbol string) {
	t.Helper()
	if err := repo.Remove(context.Background(), userID, symbol); err != nil {
		t.Fatalf("Remove(%s): %v", symbol, err)
	}
}

// FR-020, FR-021: removing deletes only that symbol, and removing it again is a no-op.
func TestRemoveIsIdempotent(t *testing.T) {
	repo, pool := newTestRepo(t)
	user := newUser(t, pool)
	add(t, repo, user, "AAPL")
	add(t, repo, user, "MSFT")

	remove(t, repo, user, "MSFT")
	remove(t, repo, user, "MSFT")

	if got := symbolsOf(list(t, repo, user)); !slices.Equal(got, []string{"AAPL"}) {
		t.Fatalf("after removing MSFT twice: %v, want [AAPL]", got)
	}
}

// FR-052: a user can't remove another user's symbol.
func TestRemoveIsPerUser(t *testing.T) {
	repo, pool := newTestRepo(t)
	alice, bob := newUser(t, pool), newUser(t, pool)
	add(t, repo, alice, "AAPL")

	remove(t, repo, bob, "AAPL")

	if got := symbolsOf(list(t, repo, alice)); !slices.Equal(got, []string{"AAPL"}) {
		t.Fatalf("alice = %v after bob's remove, want [AAPL]", got)
	}
}
