package auth

//go:generate go tool mockgen -source=repository.go -destination=mocks/repository_mock.go -package=mocks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// singleUserLockKey is the advisory lock that serialises finding or creating the app's only
// user (research R1). Any fixed number works, as long as nothing else uses it.
const singleUserLockKey = 3003001

// Repository opens transactions. The service decides what runs inside one.
type Repository interface {
	// InTx commits if fn returns nil and rolls back otherwise.
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx is one query per method, all inside the same transaction.
type Tx interface {
	// LockSingleUser holds an advisory lock until the transaction ends.
	LockSingleUser(ctx context.Context) error
	// FirstUser returns the oldest user; found is false when there is none.
	FirstUser(ctx context.Context) (u User, found bool, err error)
	CreateUser(ctx context.Context) (User, error)
	// InsertRefreshToken stores rt. Its ID is ignored: the database generates one.
	InsertRefreshToken(ctx context.Context, rt RefreshToken) error
	// FindRefreshTokenForUpdate locks the row until the transaction ends, so two refreshes
	// with the same token run one after the other.
	FindRefreshTokenForUpdate(ctx context.Context, hash []byte) (rt RefreshToken, found bool, err error)
	MarkRefreshTokenUsed(ctx context.Context, id string, at time.Time) error
	// RevokeFamily revokes every token of one sign-in. Tokens already revoked keep their time.
	RevokeFamily(ctx context.Context, familyID string, at time.Time) error
}

type repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{pool: pool}
}

func (r *repository) InTx(ctx context.Context, fn func(Tx) error) error {
	return pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return fn(&txQueries{tx: tx})
	})
}

type txQueries struct {
	tx pgx.Tx
}

func (q *txQueries) LockSingleUser(ctx context.Context) error {
	if _, err := q.tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", singleUserLockKey); err != nil {
		return fmt.Errorf("lock single user: %w", err)
	}
	return nil
}

func (q *txQueries) FirstUser(ctx context.Context) (User, bool, error) {
	var u User
	err := q.tx.QueryRow(ctx,
		"SELECT id::text, created_at FROM users ORDER BY created_at, id LIMIT 1",
	).Scan(&u.ID, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, fmt.Errorf("first user: %w", err)
	}
	return u, true, nil
}

func (q *txQueries) CreateUser(ctx context.Context) (User, error) {
	var u User
	if err := q.tx.QueryRow(ctx,
		"INSERT INTO users DEFAULT VALUES RETURNING id::text, created_at",
	).Scan(&u.ID, &u.CreatedAt); err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

func (q *txQueries) InsertRefreshToken(ctx context.Context, rt RefreshToken) error {
	if _, err := q.tx.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, family_id, token_hash, expires_at)
		 VALUES ($1::uuid, $2::uuid, $3, $4)`,
		rt.UserID, rt.FamilyID, rt.Hash, rt.ExpiresAt,
	); err != nil {
		// The error never includes the hash: pgx doesn't echo parameters.
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

func (q *txQueries) FindRefreshTokenForUpdate(ctx context.Context, hash []byte) (RefreshToken, bool, error) {
	var rt RefreshToken
	err := q.tx.QueryRow(ctx,
		`SELECT id::text, user_id::text, family_id::text, token_hash, expires_at, used_at, revoked_at
		 FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`,
		hash,
	).Scan(&rt.ID, &rt.UserID, &rt.FamilyID, &rt.Hash, &rt.ExpiresAt, &rt.UsedAt, &rt.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return RefreshToken{}, false, nil
	}
	if err != nil {
		return RefreshToken{}, false, fmt.Errorf("find refresh token: %w", err)
	}
	return rt, true, nil
}

func (q *txQueries) MarkRefreshTokenUsed(ctx context.Context, id string, at time.Time) error {
	if _, err := q.tx.Exec(ctx, "UPDATE refresh_tokens SET used_at = $2 WHERE id = $1::uuid", id, at); err != nil {
		return fmt.Errorf("mark refresh token used: %w", err)
	}
	return nil
}

func (q *txQueries) RevokeFamily(ctx context.Context, familyID string, at time.Time) error {
	if _, err := q.tx.Exec(ctx,
		"UPDATE refresh_tokens SET revoked_at = $2 WHERE family_id = $1::uuid AND revoked_at IS NULL",
		familyID, at,
	); err != nil {
		return fmt.Errorf("revoke family: %w", err)
	}
	return nil
}
