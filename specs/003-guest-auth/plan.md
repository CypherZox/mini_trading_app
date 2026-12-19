# Implementation plan: 003 Guest auth

**Branch:** `003-guest-auth` (not created) · **Date:** 2026-12-18 · **Status:** Plan, not started
**Spec:** [`spec.md`](./spec.md)
**Research:** [`research.md`](./research.md) · **Data model:** [`data-model.md`](./data-model.md) · **Contract:** [`contracts/auth.openapi.yaml`](./contracts/auth.openapi.yaml) · **Quickstart:** [`quickstart.md`](./quickstart.md)
**Follows:** `backend-service/.specify/memory/constitution.md` v1.0.0, [`../00-architecture.md`](../00-architecture.md), [`../go-conventions.md`](../go-conventions.md)

## Summary

The app has one user. `POST /v1/auth/guest` finds or creates that user and returns a short-lived access token (an HS256 JWT, 15 minutes) and a long-lived refresh token (opaque, 30 days). `POST /v1/auth/refresh` rotates the refresh token and detects reuse; `POST /v1/auth/logout` revokes a token family. `pkg/middleware.RequireAuth` checks access tokens on every protected route and puts the user ID in the request context.

This feature also brings in PostgreSQL: a `pgxpool` connection, versioned migrations applied at startup, and a Postgres service in `docker-compose.yml`.

It provides two of the three things feature 002 waits for: `middleware.RequireAuth` and `middleware.UserID`. The third, `watchlist.Service.Symbols`, isn't part of this feature (see *Gaps*).

## Technical context

| | |
|---|---|
| Language | Go 1.27 |
| HTTP | `net/http` `ServeMux`; routes join the `routes` Fx group |
| DI | Uber Fx: a new `postgres` module in `pkg/postgres`, plus the existing `auth.Module` |
| Storage | PostgreSQL 17, via `github.com/jackc/pgx/v5/pgxpool` |
| Migrations | `github.com/golang-migrate/migrate/v4` with the `pgx/v5` database driver and the `iofs` source; SQL files embedded from `services/trading/migrations`; applied at startup (research R2) |
| Tokens | `github.com/golang-jwt/jwt/v5` for access tokens (research R3); refresh tokens use `crypto/rand` and `crypto/sha256` |
| Time | Production code calls `time.Now()`. Time-dependent unit tests run in `synctest.Test` (go-conventions §6) |
| Tests | Unit tests in `make test`. Postgres tests in `make test-db`, against the docker compose Postgres (research R5) |
| Scale | One user, one replica |

### New dependencies (constitution VIII)

| Module | Why it's worth it | Rejected alternative |
|---|---|---|
| `github.com/jackc/pgx/v5` | The standard Go Postgres driver: a connection pool, context cancellation, native `uuid`, `bytea` and `timestamptz` types, and the error codes needed to tell a unique violation apart | `database/sql` + `lib/pq`: `lib/pq` is in maintenance mode, and would still be a dependency |
| `github.com/golang-migrate/migrate/v4` | Applies versioned up/down files in order, takes a lock so two processes can't migrate at once, and marks a failed migration as dirty. It also gives a CLI for running down migrations. Writing these correctly is meaningful work | A hand-written runner: about 80 lines, without dirty-state handling or a down command (research R2) |
| `github.com/golang-jwt/jwt/v5` | JWT verification has well-known traps, such as `alg: none`, algorithm confusion and comparing claims wrongly. Hand-writing it is a security risk | Hand-written HS256 with `crypto/hmac`: small, but every check would be ours to get right (research R3) |

`testcontainers-go` was considered and rejected (research R5).

## Constitution check

Checked before Phase 0, and again after Phase 1.

| Principle | Result |
|---|---|
| I. Layered design | Pass. `handler` decodes and validates the body shape; `service` holds the rules (find-or-create, rotation, reuse detection, expiry); `repository` only runs SQL. Transactions are opened by the repository through `InTx`, and the service decides what happens inside them (research R6) |
| II. Interfaces and DI | Pass. Every layer and `TokenIssuer` is an interface + private struct + `NewX`. `pkg/postgres` exposes an Fx module. Mocks are generated. The embedded migration files are an `embed.FS`, which is read-only, so not mutable package state |
| III. Explicit boundaries | Pass. `pkg/middleware` and `pkg/postgres` don't import `services/`. The middleware depends on its own `Verifier` interface, which `auth` satisfies. pgx types stay in `auth/repository.go` and `pkg/postgres` |
| IV. Focused testing | Pass. Tests cover token rules, the middleware, rotation and reuse, logout, concurrent first sign-in against real Postgres, and handlers. Expiry tests use `synctest`. No test waits in real time. Plain wiring isn't tested |
| V. Security and user data | Pass. Every non-auth route will sit behind `RequireAuth`. All three unauthenticated auth routes write data, so all three are rate limited: `guest` by the existing limiter, and `refresh` and `logout` by a second one (research R8). The user ID comes only from the verified token. Secrets come from the environment and are never logged |
| VI. Traceability | Pass. Shared middleware, `middleware.Chain`, shared error shape. Logs carry user IDs and family IDs only, never tokens, the `Authorization` header, request bodies or the key |
| VII. Resilient live data | Not applicable |
| VIII. Simplicity | Pass, with three dependencies justified above. No session table, key store or token blacklist: access tokens are short-lived instead |
| Workflow 3: architecture spec | Step 10 of *Order of work* updates `00-architecture.md` §5, §6, §9 and §12 |

**Accepted risk, recorded rather than an exception:** with one user, anyone who can reach `POST /v1/auth/guest` receives tokens for that user. This is what the owner asked for in a single-user test app. Rate limiting slows abuse, and the architecture spec already says guest sign-in doesn't prove who the caller is. Research R1 explains the choice.

## Project structure

### Documentation (`specs/003-guest-auth/`)

```
plan.md  research.md  data-model.md  quickstart.md  contracts/auth.openapi.yaml
```

### Source (`backend-service/`)

```
go.mod / go.sum              EDIT  pgx/v5, golang-migrate/v4, golang-jwt/v5
docker-compose.yml           EDIT  postgres:17 service with a health check and a named volume
Makefile                     EDIT  test-db (start Postgres, run DB tests), check (go-conventions §7)
.env.example                 EDIT  DATABASE_URL, JWT_SIGNING_KEY, ACCESS_TOKEN_TTL, REFRESH_TOKEN_TTL,
                                   REFRESH_RATE_PER_MINUTE, REFRESH_RATE_BURST (no values)
pkg/postgres/
  postgres.go                EDIT  NewPool(lc, Config) *pgxpool.Pool: pings on start, closes on stop
  migrate.go                 NEW   Migrate(ctx, databaseURL, fs.FS): applies up migrations through golang-migrate
  module.go                  NEW   fx.Module("postgres", …)
pkg/middleware/
  auth.go                    EDIT  Verifier interface, RequireAuth(Verifier) Middleware, UserID(ctx)
  auth_test.go               NEW
services/trading/migrations/
  migrations.go              NEW   package migrations; //go:embed *.sql → FS
  000001_create_users.*.sql  EDIT  users table
  000002_create_watchlist_items.*.sql  EDIT  watchlist_items per architecture §9 (research R7)
  000003_create_refresh_tokens.*.sql   NEW
services/trading/internal/
  config/config.go           EDIT  new fields, a duration helper, a base64 key check
  app/app.go                 EDIT  postgres.Module, run migrations before the server, provide middleware.Verifier
  auth/
    model.go                 EDIT  User, RefreshToken, TokenPair, errors
    token.go                 EDIT  TokenIssuer: Issue(userID) and Verify(token)
    token_test.go            EDIT
    repository.go            EDIT  Repository with InTx(ctx, func(Tx) error); Tx with the queries
    repository_test.go       NEW   against Postgres; skipped without TEST_DATABASE_URL
    service.go               EDIT  Guest, Refresh, Logout
    service_test.go          NEW   generated mocks + synctest
    dto.go                   NEW   request/response types, decodeJSON (4 KB, unknown fields rejected)
    handler.go               EDIT  CreateGuest, Refresh, Logout
    handler_test.go          EDIT
    routes.go                EDIT  three routes, each rate limited, each with no-store
    module.go                EDIT  providers, second limiter under fx.Private
    mocks/                   GEN   *_mock.go
```

## Design

### Config

| Variable | Field | Rule |
|---|---|---|
| `DATABASE_URL` | `DatabaseURL string` | Required |
| `JWT_SIGNING_KEY` | `JWTSigningKey []byte` | Required; standard base64; at least 32 bytes once decoded. The error names the variable and the rule, never the value |
| `ACCESS_TOKEN_TTL` | `AccessTokenTTL time.Duration` | Default `15m`; must be positive |
| `REFRESH_TOKEN_TTL` | `RefreshTokenTTL time.Duration` | Default `720h`; must be greater than `ACCESS_TOKEN_TTL` |
| `REFRESH_RATE_PER_MINUTE`, `REFRESH_RATE_BURST` | ints | Default 30 and 10 (research R8) |

Generate a key with `openssl rand -base64 32`.

### Postgres (`pkg/postgres`)

- `NewPool` parses `DATABASE_URL`, creates a `pgxpool.Pool`, and registers Fx hooks: `OnStart` pings with the start context, so a wrong URL stops startup; `OnStop` closes the pool.
- `Migrate` runs every pending up migration from an `fs.FS` through golang-migrate's `iofs` source and `pgx/v5` driver. "No change" isn't an error. A dirty database stops startup with the version number, so a person can fix it.
- `app.go` runs `Migrate` in an `fx.Invoke` placed before `httpx.RunServer`, so the server never starts against an old schema.

### Access tokens (`auth/token.go`)

```go
type TokenIssuer interface {
    Issue(userID string) (token string, expiresAt time.Time, err error)
    Verify(token string) (userID string, err error) // satisfies middleware.Verifier
}
```

- **Issue:** HS256; header `kid` = the first 8 bytes of `SHA-256(key)`, base64url (research R4). Claims: `iss` `sarwa-mini-trading`, `aud` `["mini-trading-app"]`, `sub` the user UUID, `iat` = `nbf` = now, `exp` = now + `ACCESS_TOKEN_TTL`, `jti` 16 random bytes in base64url.
- **Verify:** `jwt.Parse` with `WithValidMethods([]string{"HS256"})`, `WithExpirationRequired()`, `WithIssuer(...)`, `WithAudience(...)`, `WithIssuedAt()` and `WithLeeway(30*time.Second)`. The key function returns the key only if the token's `kid` equals the current one. `sub` must parse as a UUID. Every failure returns one sentinel, `ErrInvalidToken`; the reason is kept only for tests and debug logs.

### Middleware (`pkg/middleware/auth.go`)

```go
type Verifier interface{ Verify(token string) (userID string, err error) }
func RequireAuth(v Verifier) Middleware
func UserID(ctx context.Context) (string, bool)
```

- Reads exactly one `Authorization` header in the form `Bearer <token>`, with the scheme case-insensitive.
- On any failure: `401`, `WWW-Authenticate: Bearer error="invalid_token"` (just `Bearer` when the header is missing), and `httpx.WriteError(..., "unauthorized", "Sign in again.")`. The next handler isn't called.
- On success, stores the user ID under an unexported context key type.

### Refresh tokens

- 32 bytes from `crypto/rand`, base64url without padding. Only `SHA-256(token)` is stored, in `token_hash`. Lookups use an equality match on the hash, which the unique index makes exact. A timing difference can't leak anything useful, because the input is already a hash.
- Each sign-in starts a new **family** (`family_id`). Each rotation creates a new row in the same family, with `expires_at = now + REFRESH_TOKEN_TTL`, so the lifetime slides (research R9).

### Service (`auth/service.go`)

```go
type Service interface {
    Guest(ctx) (TokenPair, error)
    Refresh(ctx, refreshToken string) (TokenPair, error)
    Logout(ctx, refreshToken string) error
}
```

| Method | Inside one transaction (`repo.InTx`) | Result |
|---|---|---|
| `Guest` | `LockSingleUser` (`pg_advisory_xact_lock`) → `FirstUser`, or `CreateUser` if there is none → `InsertRefreshToken` with a new family | A new pair |
| `Refresh` | `FindRefreshTokenForUpdate(hash)` (`SELECT … FOR UPDATE`) → not found or `expires_at <= now`: `ErrInvalidRefreshToken` → `used_at` or `revoked_at` set: `RevokeFamily`, then `ErrRefreshTokenReused` → otherwise `MarkRefreshTokenUsed`, `InsertRefreshToken` in the same family | A new pair, or an error |
| `Logout` | `FindRefreshTokenForUpdate(hash)`; if found, `RevokeFamily` | Always `nil` unless the database fails |

- **The reuse case must commit.** The family is revoked, then the error is returned. So the function passed to `InTx` returns `nil` along with an outcome value, and `Refresh` returns `ErrRefreshTokenReused` after the commit. If the callback returned the error, the revocation would roll back (research R6).
- `now` is `time.Now()`, passed into queries as a parameter rather than using SQL `now()`, so `synctest` controls every expiry comparison.
- The access token is issued after the transaction commits.
- Logs: `user_id` and `family_id` on guest, refresh and reuse (reuse at `warn`), and on logout only if a family was found.

### Repository (`auth/repository.go`)

```go
type Repository interface { InTx(ctx context.Context, fn func(Tx) error) error }
type Tx interface {
    LockSingleUser(ctx) error
    FirstUser(ctx) (User, bool, error)
    CreateUser(ctx) (User, error)
    InsertRefreshToken(ctx, RefreshToken) error
    FindRefreshTokenForUpdate(ctx, hash []byte) (RefreshToken, bool, error)
    MarkRefreshTokenUsed(ctx, id string, at time.Time) error
    RevokeFamily(ctx, familyID string, at time.Time) error // sets revoked_at where it is null
}
```

`InTx` uses `pgx.BeginTxFunc`. SQL is in this file only; pgx types don't leave it.

### Handlers, DTOs and routes

- `decodeJSON(w, r, dst)`: `http.MaxBytesReader(w, r.Body, 4096)`, a `json.Decoder` with `DisallowUnknownFields()`, and a check that nothing follows the object. Every failure is `400 invalid_request`. `guest` accepts an empty body or `{}`.
- `refresh` and `logout` require a non-empty `refreshToken`, otherwise `400 invalid_request`.
- Every response from the three routes, errors included, has `Cache-Control: no-store`. A small `noStore` middleware sets it first in each chain.
- Errors: `ErrInvalidRefreshToken` → `401 invalid_refresh_token`; `ErrRefreshTokenReused` → `401 refresh_token_reused`; anything else → `500 internal`, logged without request data.
- Routes: `POST /v1/auth/guest` → `Chain(CreateGuest, noStore, guestLimiter.Limit)`; `POST /v1/auth/refresh` and `POST /v1/auth/logout` → `Chain(…, noStore, refreshLimiter.Limit)`.

The response shape is in [`contracts/auth.openapi.yaml`](./contracts/auth.openapi.yaml). All times are milliseconds since the epoch.

## Testing

| Area | Tests | Where |
|---|---|---|
| Token | Valid round trip; expired, including within and beyond the 30-second leeway (`synctest`); `alg: none`; HS384 and RS256 headers; wrong key; wrong `kid`; wrong `iss`; wrong `aud`; missing `exp`; `nbf` in the future; a tampered payload with the original signature; `sub` that isn't a UUID; claims contain only the listed fields | `auth/token_test.go` |
| Middleware | No header, wrong scheme, two headers, empty token, verifier error → 401 + `WWW-Authenticate` + shared shape + next not called; success → next called and `UserID` returns the ID | `pkg/middleware/auth_test.go` |
| Service | Guest creates a user when there is none and reuses one when there is; a guest pair uses a new family; refresh rotates (old marked used, new in the same family); unknown or expired → `ErrInvalidRefreshToken` (`synctest` moves past the TTL); used or revoked → family revoked, `ErrRefreshTokenReused`, and the transaction callback returns `nil`; logout of an unknown token → `nil`, no revoke | `auth/service_test.go` (mocks) |
| Postgres | Migrations apply up and down cleanly; **20 concurrent `Guest` calls create exactly one user**; `FOR UPDATE` makes the second of two concurrent refreshes with the same token see it as used; `RevokeFamily` revokes every row in the family and nothing else; deleting a user cascades to its tokens | `auth/repository_test.go`, `make test-db` |
| Handlers | Each route: success status and body shape (fixtures in `testdata/`), `Cache-Control: no-store` on success and errors, 400 for an unknown field / oversized body / trailing data / missing token, 401 codes mapped from service errors, 500 without details, logout always 204 | `auth/handler_test.go` |

Postgres tests create their own schema named after the test run, migrate it, and drop it afterwards, so they never touch development data.

## Order of work

1. Config, `.env.example`, `docker-compose.yml`, Makefile `test-db` and `check`.
2. `pkg/postgres`: pool, migrations, module. Migrations `000001`–`000003`.
3. Token issuer and its tests (test first).
4. `pkg/middleware/auth.go` and its tests (test first).
5. Repository and its Postgres tests (test first, `make test-db`).
6. Service and its tests (test first).
7. DTOs, handlers and their tests (test first).
8. Routes, the second limiter, `auth.Module`.
9. `app.go`: `postgres.Module`, migrations before the server, `middleware.Verifier` from `auth.TokenIssuer`. Run quickstart.
10. Update `00-architecture.md` §5 (single user, find-or-create, the new lifetimes and rotation), §6 (three auth routes, Built; `unauthorized`, `invalid_request`, `invalid_refresh_token`, `refresh_token_reused`), §9 (`refresh_tokens`) and §12 (new variables under Built).

## Risks

| Risk | Mitigation |
|---|---|
| Anyone who reaches the server can sign in as the one user | Accepted for a single-user test app (research R1); rate limited; documented in architecture §5 |
| A client sends the same refresh token twice, such as on a retry after a timeout, and is logged out by reuse detection | Expected behaviour. The client must store the new pair before retrying anything, and on `refresh_token_reused` it calls `guest` again |
| The signing key leaks | Change `JWT_SIGNING_KEY`: the `kid` changes with it, so every old access token fails at once. Refresh tokens are unaffected |
| `refresh_tokens` grows forever | One user and 30-day lifetimes keep it small. A cleanup job is future work |
| `make test` stays green while Postgres tests are skipped | `make check` stays hermetic, and the 003 definition of done includes `make test-db` |

## Complexity tracking

Empty: no constitution exceptions.

## Gaps

- **The watchlist isn't in this feature.** Feature 002's wiring needs `watchlist.Service.Symbols` as well as `RequireAuth` and `UserID`. It needs its own feature: the `PUT`/`DELETE`/`GET /v1/watchlist` routes, the 24-symbol cap (`409 watchlist_full`) and the reader. Only its table is created here (research R7).
