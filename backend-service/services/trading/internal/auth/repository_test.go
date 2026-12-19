package auth

// Postgres integration tests. They skip unless TEST_DATABASE_URL is set; run them with
// `make test-db`. Each test gets its own schema (pgtest). They don't use synctest: the
// database has its own clock, so times are passed in explicitly.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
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

func randomHash(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return sum[:]
}

// dbTime is a time Postgres stores without rounding (microseconds).
func dbTime(t time.Time) time.Time { return t.Truncate(time.Microsecond) }

func createUser(t *testing.T, repo Repository) User {
	t.Helper()
	var u User
	err := repo.InTx(context.Background(), func(tx Tx) error {
		var err error
		u, err = tx.CreateUser(context.Background())
		return err
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

func insertToken(t *testing.T, repo Repository, rt RefreshToken) {
	t.Helper()
	if err := repo.InTx(context.Background(), func(tx Tx) error {
		return tx.InsertRefreshToken(context.Background(), rt)
	}); err != nil {
		t.Fatalf("insert refresh token: %v", err)
	}
}

func findToken(t *testing.T, repo Repository, hash []byte) (RefreshToken, bool) {
	t.Helper()
	var (
		rt    RefreshToken
		found bool
	)
	if err := repo.InTx(context.Background(), func(tx Tx) error {
		var err error
		rt, found, err = tx.FindRefreshTokenForUpdate(context.Background(), hash)
		return err
	}); err != nil {
		t.Fatalf("find refresh token: %v", err)
	}
	return rt, found
}

func TestFirstUserOnEmptyTableIsNotFound(t *testing.T) {
	repo, _ := newTestRepo(t)
	err := repo.InTx(context.Background(), func(tx Tx) error {
		_, found, err := tx.FirstUser(context.Background())
		if found {
			t.Error("found a user in an empty table")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCreateUserThenFirstUserReturnsIt(t *testing.T) {
	repo, _ := newTestRepo(t)
	created := createUser(t, repo)
	if created.ID == "" || created.CreatedAt.IsZero() {
		t.Fatalf("created user = %+v, want an ID and a creation time", created)
	}

	err := repo.InTx(context.Background(), func(tx Tx) error {
		got, found, err := tx.FirstUser(context.Background())
		if !found || got.ID != created.ID {
			t.Errorf("FirstUser = %+v, %v; want %s", got, found, created.ID)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// FR-002, SC-001: concurrent first sign-ins create exactly one user.
func TestConcurrentFindOrCreateMakesOneUser(t *testing.T) {
	repo, pool := newTestRepo(t)
	const n = 20

	ids := make([]string, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = repo.InTx(context.Background(), func(tx Tx) error {
				ctx := context.Background()
				if err := tx.LockSingleUser(ctx); err != nil {
					return err
				}
				u, found, err := tx.FirstUser(ctx)
				if err != nil {
					return err
				}
				if !found {
					if u, err = tx.CreateUser(ctx); err != nil {
						return err
					}
				}
				ids[i] = u.ID
				return nil
			})
		})
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM users").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("users = %d, want 1", count)
	}
	for i, id := range ids {
		if id != ids[0] {
			t.Errorf("call %d got user %s, call 0 got %s", i, id, ids[0])
		}
	}
}

func TestInsertThenFindRefreshTokenRoundTrips(t *testing.T) {
	repo, _ := newTestRepo(t)
	user := createUser(t, repo)
	want := RefreshToken{
		UserID:    user.ID,
		FamilyID:  "6f9619ff-8b86-4d01-b42d-00cf4fc964ff",
		Hash:      randomHash(t),
		ExpiresAt: dbTime(time.Now().Add(720 * time.Hour)),
	}
	insertToken(t, repo, want)

	got, found := findToken(t, repo, want.Hash)
	if !found {
		t.Fatal("token not found by its hash")
	}
	if got.ID == "" {
		t.Error("ID is empty; the database should generate it")
	}
	if got.UserID != want.UserID || got.FamilyID != want.FamilyID || !bytes.Equal(got.Hash, want.Hash) ||
		!got.ExpiresAt.Equal(want.ExpiresAt) || got.UsedAt != nil || got.RevokedAt != nil {
		t.Errorf("found %+v, want %+v", got, want)
	}

	if _, found := findToken(t, repo, randomHash(t)); found {
		t.Error("an unknown hash was found")
	}
}

// data-model.md refresh_tokens.token_hash is unique.
func TestInsertRefreshTokenRejectsDuplicateHash(t *testing.T) {
	repo, _ := newTestRepo(t)
	user := createUser(t, repo)
	rt := RefreshToken{
		UserID:    user.ID,
		FamilyID:  "6f9619ff-8b86-4d01-b42d-00cf4fc964ff",
		Hash:      randomHash(t),
		ExpiresAt: time.Now().Add(time.Hour),
	}
	insertToken(t, repo, rt)

	err := repo.InTx(context.Background(), func(tx Tx) error {
		return tx.InsertRefreshToken(context.Background(), rt)
	})
	if err == nil {
		t.Fatal("second insert with the same hash succeeded")
	}
}

// data-model.md refresh_tokens.user_id cascades on delete.
func TestDeletingUserDeletesItsTokens(t *testing.T) {
	repo, pool := newTestRepo(t)
	user := createUser(t, repo)
	hash := randomHash(t)
	insertToken(t, repo, RefreshToken{
		UserID:    user.ID,
		FamilyID:  "6f9619ff-8b86-4d01-b42d-00cf4fc964ff",
		Hash:      hash,
		ExpiresAt: time.Now().Add(time.Hour),
	})

	if _, err := pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", user.ID); err != nil {
		t.Fatal(err)
	}
	if _, found := findToken(t, repo, hash); found {
		t.Error("token still exists after its user was deleted")
	}
}

// data-model.md refresh_tokens.used_at is set when a token is rotated.
func TestMarkRefreshTokenUsedSetsUsedAt(t *testing.T) {
	repo, _ := newTestRepo(t)
	user := createUser(t, repo)
	hash := randomHash(t)
	insertToken(t, repo, RefreshToken{
		UserID: user.ID, FamilyID: "6f9619ff-8b86-4d01-b42d-00cf4fc964ff",
		Hash: hash, ExpiresAt: time.Now().Add(time.Hour),
	})
	rt, _ := findToken(t, repo, hash)
	usedAt := dbTime(time.Now())

	if err := repo.InTx(context.Background(), func(tx Tx) error {
		return tx.MarkRefreshTokenUsed(context.Background(), rt.ID, usedAt)
	}); err != nil {
		t.Fatal(err)
	}

	got, _ := findToken(t, repo, hash)
	if got.UsedAt == nil || !got.UsedAt.Equal(usedAt) {
		t.Fatalf("UsedAt = %v, want %v", got.UsedAt, usedAt)
	}
}

// FR-030, edge case "same refresh token sent twice at once": FOR UPDATE makes the second
// transaction wait for the first, so it sees the token as used.
func TestFindRefreshTokenForUpdateSerialisesConcurrentRefreshes(t *testing.T) {
	repo, _ := newTestRepo(t)
	user := createUser(t, repo)
	hash := randomHash(t)
	insertToken(t, repo, RefreshToken{
		UserID: user.ID, FamilyID: "6f9619ff-8b86-4d01-b42d-00cf4fc964ff",
		Hash: hash, ExpiresAt: time.Now().Add(time.Hour),
	})
	ctx := context.Background()

	firstLocked := make(chan struct{})
	releaseFirst := make(chan struct{})
	// If the test fails early, this cleanup (run before pgtest's) lets the first transaction
	// finish, so the pool can close instead of hanging.
	release := sync.OnceFunc(func() { close(releaseFirst) })
	t.Cleanup(release)
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- repo.InTx(ctx, func(tx Tx) error {
			rt, _, err := tx.FindRefreshTokenForUpdate(ctx, hash)
			if err != nil {
				return err
			}
			close(firstLocked)
			<-releaseFirst
			return tx.MarkRefreshTokenUsed(ctx, rt.ID, time.Now())
		})
	}()
	<-firstLocked

	secondSaw := make(chan RefreshToken, 1)
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- repo.InTx(ctx, func(tx Tx) error {
			rt, _, err := tx.FindRefreshTokenForUpdate(ctx, hash)
			secondSaw <- rt
			return err
		})
	}()

	// The second transaction must still be waiting on the row lock.
	select {
	case <-secondSaw:
		t.Fatal("second transaction read the row while the first held its lock")
	case <-time.After(200 * time.Millisecond):
	}

	release()
	if err := <-firstDone; err != nil {
		t.Fatalf("first transaction: %v", err)
	}
	if err := <-secondDone; err != nil {
		t.Fatalf("second transaction: %v", err)
	}
	if rt := <-secondSaw; rt.UsedAt == nil {
		t.Fatal("second transaction saw the token as unused")
	}
}

// FR-032, FR-033: revoking a family revokes all of its tokens and no other session's.
// data-model.md refresh_tokens.revoked_at keeps its first value.
func TestRevokeFamilyRevokesOnlyThatFamily(t *testing.T) {
	repo, pool := newTestRepo(t)
	user := createUser(t, repo)
	const (
		family      = "6f9619ff-8b86-4d01-b42d-00cf4fc964ff"
		otherFamily = "0e3f1c2a-7b4d-4e5f-8a9b-1c2d3e4f5a6b"
	)
	earlier := dbTime(time.Now().Add(-time.Hour))
	revokeAt := dbTime(time.Now())

	used, fresh, alreadyRevoked, other := randomHash(t), randomHash(t), randomHash(t), randomHash(t)
	for _, rt := range []RefreshToken{
		{UserID: user.ID, FamilyID: family, Hash: used, ExpiresAt: time.Now().Add(time.Hour)},
		{UserID: user.ID, FamilyID: family, Hash: fresh, ExpiresAt: time.Now().Add(time.Hour)},
		{UserID: user.ID, FamilyID: family, Hash: alreadyRevoked, ExpiresAt: time.Now().Add(time.Hour)},
		{UserID: user.ID, FamilyID: otherFamily, Hash: other, ExpiresAt: time.Now().Add(time.Hour)},
	} {
		insertToken(t, repo, rt)
	}
	ctx := context.Background()
	revoke := func(familyID string, at time.Time) {
		t.Helper()
		if err := repo.InTx(ctx, func(tx Tx) error { return tx.RevokeFamily(ctx, familyID, at) }); err != nil {
			t.Fatal(err)
		}
	}
	// Revoke one row early by hand, so we can check its timestamp is kept.
	if _, err := pool.Exec(ctx, "UPDATE refresh_tokens SET revoked_at = $2 WHERE token_hash = $1", alreadyRevoked, earlier); err != nil {
		t.Fatal(err)
	}

	revoke(family, revokeAt)

	for name, hash := range map[string][]byte{"used": used, "fresh": fresh} {
		if rt, _ := findToken(t, repo, hash); rt.RevokedAt == nil || !rt.RevokedAt.Equal(revokeAt) {
			t.Errorf("%s token RevokedAt = %v, want %v", name, rt.RevokedAt, revokeAt)
		}
	}
	if rt, _ := findToken(t, repo, alreadyRevoked); rt.RevokedAt == nil || !rt.RevokedAt.Equal(earlier) {
		t.Errorf("already revoked token RevokedAt = %v, want its original %v", rt.RevokedAt, earlier)
	}
	if rt, _ := findToken(t, repo, other); rt.RevokedAt != nil {
		t.Errorf("other family's token was revoked at %v", rt.RevokedAt)
	}
}
