# Feature 003: Research

Phase 0 for [`plan.md`](./plan.md). The owner's requirements left no open questions about what to build. These are the decisions about how, with the alternatives that were rejected.

## R1: One user, created exactly once

- **Decision:** `Guest` runs in one transaction that first takes `pg_advisory_xact_lock(3003001)`, then reads the first user, and creates one only if there is none. The lock is released when the transaction ends. The number is a fixed constant, named in `repository.go`.
- **Rationale:** concurrent first calls queue on the lock, so the second caller sees the user the first one created. The schema stays a normal multi-user schema, so supporting more users later means changing one service method, not a migration. The lock is held for a few milliseconds and only by `Guest`.
- **Alternatives considered:**
  - A singleton index (`CREATE UNIQUE INDEX ON users ((true))`) with `INSERT … ON CONFLICT DO NOTHING`: the database enforces the rule even against manual inserts, but the schema itself would forbid a second user, and undoing that needs a migration.
  - `SERIALIZABLE` isolation with retries: correct, but needs retry handling for a case the lock avoids.
  - A Go mutex: only protects one process. A second replica or a manual script would get around it.
- **Consequence:** anyone who reaches `POST /v1/auth/guest` gets tokens for the one user. This is accepted for a single-user test app (plan *Risks*). Architecture §5 must stop saying that each install gets its own user.

## R2: How migrations run

- **Decision:** golang-migrate v4, with the `iofs` source reading an `embed.FS` from `services/trading/migrations` and the `pgx/v5` database driver (URL scheme `pgx5://`). They're applied at startup, before the HTTP server starts. Down migrations are run by hand with the `migrate` CLI.
- **Rationale:** it tracks the applied version, takes a database lock so two processes can't migrate at the same time, and marks a half-applied migration as dirty instead of carrying on. Embedding the files means the binary and its schema can't drift apart.
- **Alternatives considered:** a hand-written runner of about 80 lines. It would apply up files in order, but without dirty-state handling, locking or a down command. Rejected, because those are the parts that go wrong.
- **Rule:** a migration file that has been applied anywhere is never edited. Changes go in a new file.

## R3: The JWT library

- **Decision:** `github.com/golang-jwt/jwt/v5`.
- **Rationale:** the risky parts of JWT verification are already handled and tested there: the algorithm allow-list (`WithValidMethods`), refusing `none` unless explicitly allowed, comparing `aud`/`iss`, requiring `exp`, and leeway. v5 checks `exp`, `nbf` and `iat` against `time.Now()`, which `synctest` controls in tests.
- **Alternatives considered:** a hand-written HS256 implementation with `crypto/hmac`. It's small, but every check would be ours to get right and keep right. `lestrrat-go/jwx` covers JWE/JWK too, which we don't need.

## R4: Key ID (`kid`)

- **Decision:** `kid` = base64url of the first 8 bytes of `SHA-256(signing key)`. Verify accepts only the current `kid`.
- **Rationale:** the ID changes automatically whenever the key changes, so there's no separate setting to forget. Supporting an old key during a rotation later means adding a second key to a lookup by `kid`, with no token format change. Eight bytes of a hash reveal nothing useful about a 32-byte random key.
- **Alternatives considered:** a `JWT_KEY_ID` setting, which is one more thing to keep in step with the key.

## R5: Postgres in tests

- **Decision:** the `postgres` service in `docker-compose.yml`. `make test-db` starts it (`docker compose up -d --wait postgres`) and runs `go test -race ./...` with `TEST_DATABASE_URL` set. Without that variable, Postgres tests call `t.Skip` and give the reason. Each test package creates a schema with a random name, migrates it and drops it afterwards.
- **Rationale:** no new Go dependency; the same image as development; tests can't touch development data. `make test` and `make check` stay fast and hermetic.
- **Alternatives considered:** `testcontainers-go`. It starts its own container from inside `go test`, which is convenient, but it brings a Docker client and a large dependency tree into `go.mod` for one test file. Constitution VIII rejects that.
- **Rule:** Postgres tests don't use `synctest`. A bubble can't fake time for the database, and pool goroutines started inside a bubble must all exit before it ends. These tests pass explicit timestamps instead, and never sleep.

## R6: Transactions without breaking the layers

- **Decision:** `Repository.InTx(ctx, fn func(Tx) error)` opens a transaction with `pgx.BeginTxFunc`. `Tx` has one method per query. The service writes the steps inside `fn`.
- **Rationale:** the business rules (reuse means revoking the family; expired means invalid) stay in the service, and SQL stays in the repository (constitution I). The service tests a generated `Tx` mock.
- **Gotcha:** when reuse is detected, the family's revocation must be committed, even though the request fails. `fn` therefore returns `nil` and records the outcome in a variable; `Refresh` returns `ErrRefreshTokenReused` after `InTx` returns. Returning the error from `fn` would roll the revocation back. A service test checks this.
- **Alternatives considered:** one repository method per use case, such as `RotateRefreshToken`. That puts the reuse rule in SQL code, which constitution I forbids.

## R7: The empty `000002_create_watchlist_items` files

- **Decision:** fill in `000002` now with the table from architecture §9: `user_id uuid REFERENCES users ON DELETE CASCADE`, `symbol text`, `created_at timestamptz`, primary key `(user_id, symbol)`, and an index on `(user_id, created_at DESC)` for "newest first".
- **Rationale:** golang-migrate would record an empty `000002` as applied, and would never run it again after it was filled in, so the watchlist table would never exist. Writing it now is schema only; the watchlist feature builds the code.
- **Alternatives considered:** deleting the `000002` files and numbering refresh tokens `000002`. That contradicts the owner's numbering and leaves the watchlist table to a later, out-of-order migration.

## R8: Rate limits for refresh and logout

- **Decision:** one second limiter, `refreshLimiter`, private to `auth.Module`, shared by `POST /v1/auth/refresh` and `POST /v1/auth/logout`. Defaults: 30 a minute with a burst of 10 per IP.
- **Rationale:** constitution V requires a rate limit on every unauthenticated route that writes data. Logout revokes rows, so it counts. A refresh happens about every 15 minutes per device, so 30 a minute is far above normal use and still slows guessing. Guessing a 256-bit token isn't realistic anyway.
- **Alternatives considered:** a third limiter just for logout, which adds config for no benefit; and sharing the guest limiter, which would let refreshes use up the sign-in budget.

## R9: Refresh lifetime

- **Decision:** sliding. Each rotation's new token expires `REFRESH_TOKEN_TTL` (30 days) after it was issued.
- **Rationale:** a device that opens the app at least once a month stays signed in, which suits a guest who has no password to sign in again with. Reuse detection and logout still end a family at once.
- **Alternatives considered:** a fixed family expiry 30 days after sign-in, which forces a new guest sign-in every month for no security gain when there's only one user.

## R10: Error codes

| Status | Code | When |
|---|---|---|
| 400 | `invalid_request` | Malformed JSON, unknown field, trailing data, body over 4 KB, missing `refreshToken` |
| 401 | `unauthorized` | `RequireAuth`: missing, malformed, expired or otherwise invalid access token |
| 401 | `invalid_refresh_token` | Unknown or expired refresh token |
| 401 | `refresh_token_reused` | A used or revoked refresh token; the whole family is now revoked |
| 429 | `rate_limited` | Existing limiter behaviour, with `Retry-After` |
| 500 | `internal` | Anything else; no details |

One `unauthorized` code covers every access-token failure, so the response doesn't tell an attacker which check failed. The client's rule is simple: on `401 unauthorized`, refresh once and retry; on any refresh failure, call `guest`.
