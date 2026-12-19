---
description: "Task list for feature 003: single guest user and token authentication"
---

# Tasks: 003 Guest auth

**Input**: [`plan.md`](./plan.md), [`spec.md`](./spec.md), [`research.md`](./research.md), [`data-model.md`](./data-model.md), [`contracts/auth.openapi.yaml`](./contracts/auth.openapi.yaml), [`quickstart.md`](./quickstart.md), `backend-service/.specify/memory/constitution.md` and [`../go-conventions.md`](../go-conventions.md)

**Tests**: Requested, test first. Constitution IV: tests cover logic, middleware and handlers; config, wiring and plain types get none.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel with other [P] tasks in the same phase (different files, no dependency between them)
- **[US1]–[US5]**: user stories from spec.md

## Conventions

- Paths are relative to `backend-service/`. `auth/` means `services/trading/internal/auth/`.
- **Check gate**, run from `backend-service/` at the end of every implementation task. Fix the code until every step passes:
  1. `make generate`
  2. `gofmt -l .`, which must print nothing
  3. `make vet`
  4. `make build`
  5. `make test`
- **DB gate**: tasks marked *(DB)* also run `make test-db`, which starts the compose Postgres and runs the Postgres tests.
- **Test-first tasks** must fail for the expected reason before the matching implementation. Don't run the check gate after them, because Go won't compile a test that refers to missing code.
- **Time**: unit tests that depend on time run inside `synctest.Test` and move time with `time.Sleep`. Production code calls `time.Now()` directly (go-conventions §6). Postgres tests don't use `synctest`; they pass explicit timestamps (research R5).
- **Mocks**: `//go:generate go tool mockgen -source=<file>.go -destination=mocks/<file>_mock.go -package=mocks` (go-conventions §6).
- **Logging**: never log a token, a refresh token, its hash, the `Authorization` header, a request body or the signing key. Log `user_id` and `family_id` only (FR-050, FR-051).
- **Explanations**: after each task, explain the change to the project owner on its own terms: why it was made, the idea behind it, and any effect on the React Native client (constitution workflow 5).

---

## Phase 1: Setup

- [X] T001 Add the three dependencies justified in plan.md *New dependencies*: `go get github.com/jackc/pgx/v5 github.com/golang-migrate/migrate/v4 github.com/golang-jwt/jwt/v5`, in `go.mod` / `go.sum`. No others. Then run the check gate.
- [X] T002 [P] Extend `Config` in `services/trading/internal/config/config.go` as in plan.md *Design → Config*: `DatabaseURL` (required); `JWTSigningKey []byte` (required, standard base64, at least 32 bytes decoded); `AccessTokenTTL` (default `15m`, positive); `RefreshTokenTTL` (default `720h`, greater than `AccessTokenTTL`); `RefreshRatePerMinute` (default 30) and `RefreshRateBurst` (default 10). Add a `duration(key, fallback)` helper. Every error goes through the existing `errors.Join` and names the variable and the rule, never the value (FR-055). No test (config). Then run the check gate, and tell the owner to add `DATABASE_URL` and `JWT_SIGNING_KEY` to their own `.env` (`openssl rand -base64 32`). The server won't start without them.
- [X] T003 [P] Add `DATABASE_URL=`, `JWT_SIGNING_KEY=`, `ACCESS_TOKEN_TTL=15m`, `REFRESH_TOKEN_TTL=720h`, `REFRESH_RATE_PER_MINUTE=30` and `REFRESH_RATE_BURST=10` to `.env.example`. Leave the secrets empty, with comments explaining how to generate the key, and give the compose URL as an example. Then run the check gate.
- [X] T004 [P] Add a `postgres` service to `docker-compose.yml`: `postgres:17`, user, password and database `trading`, port `5432`, a `pg_isready` health check and a named volume. Add Makefile targets `test-db` (`docker compose up -d --wait postgres`, then `TEST_DATABASE_URL=postgres://trading:trading@localhost:5432/trading?sslmode=disable go test -race ./...`) and `check` (generate, vet, `go test -race ./...`, and a check that `gofmt -l .` prints nothing; go-conventions §7). Then run the check gate, and run `make test-db` once to show Postgres starts.

---

## Phase 2: Foundational

**⚠️ No user story can start until this phase is complete.**

- [X] T005 [P] Write `services/trading/migrations/000001_create_users.up.sql` and `.down.sql`, as in data-model.md `users.id` and `users.created_at`.
- [X] T006 [P] Write `services/trading/migrations/000002_create_watchlist_items.up.sql` and `.down.sql`, as in data-model.md `watchlist_items.user_id`, `watchlist_items.symbol`, `watchlist_items.created_at`, plus its primary key and index (research R7). Schema only, no code.
- [X] T007 [P] Write `services/trading/migrations/000003_create_refresh_tokens.up.sql` and `.down.sql`, as in data-model.md `refresh_tokens.id`, `.user_id`, `.family_id`, `.token_hash` (unique, 32 bytes), `.expires_at`, `.used_at`, `.revoked_at`, `.created_at`, and the `(family_id)` index.
- [X] T008 Add `services/trading/migrations/migrations.go` (package `migrations`) with `//go:embed *.sql` exposing `FS embed.FS`. Then run the check gate.
- [X] T009 [P] Implement `NewPool(lc fx.Lifecycle, cfg Config) (*pgxpool.Pool, error)` in `pkg/postgres/postgres.go` (ping on `OnStart`, close on `OnStop`) and `Module = fx.Module("postgres", …)` in `pkg/postgres/module.go`. `pkg/postgres` MUST NOT import `services/`. No test (wiring). Then run the check gate.
- [X] T010 [P] Implement `Migrate(ctx context.Context, databaseURL string, migrations fs.FS) error` in `pkg/postgres/migrate.go`: golang-migrate with the `iofs` source and the `pgx/v5` driver (`pgx5://` scheme). `ErrNoChange` isn't an error; a dirty database returns an error naming the version; the URL is never included in errors or logs. Then run the check gate.
- [X] T011 Implement the shared Postgres test helper `pgtest.New(t, migrations fs.FS) *pgxpool.Pool` in `pkg/postgres/pgtest/pgtest.go`. It skips with a clear reason when `TEST_DATABASE_URL` is unset; creates a schema with a random name; connects with `search_path` set to it; runs `postgres.Migrate`; and drops the schema in `t.Cleanup` (research R5). Then run the check gate.
- [X] T012 Write `services/trading/migrations/migrations_test.go`: in a fresh schema, migrate up, check the three tables exist, migrate all the way down, check they're gone, and migrate up again. Then run the check gate and the DB gate *(DB)*.
- [X] T013 [P] Define `User`, `RefreshToken`, `TokenPair` and the sentinels `ErrInvalidToken`, `ErrInvalidRefreshToken` and `ErrRefreshTokenReused` in `auth/model.go`, as in data-model.md *Domain types* (`RefreshToken.UsedAt` and `RefreshToken.RevokedAt` are pointers, so they can be nil). No test. Then run the check gate.
- [X] T014 Test first: write `auth/token_test.go` (package `auth_test`), in `synctest.Test`. Cover:
  - round trip: `Issue`, then `Verify` returns the same user ID; the header has `alg` HS256 and the expected `kid`; the claims are exactly `iss`, `aud`, `sub`, `iat`, `nbf`, `exp`, `jti` (data-model.md *Access token claims*), and `exp` − `iat` = 15 minutes
  - rejected with `ErrInvalidToken`:
    - expired by 31 seconds, while expired by 29 seconds is still accepted (30-second leeway)
    - `alg: none`
    - an HS384 header
    - an RS256 header
    - signed with another key
    - a wrong `kid`
    - a wrong `iss`
    - a wrong `aud`
    - no `exp`
    - `nbf` 31 seconds in the future
    - a tampered payload with the original signature
    - `sub` that isn't a UUID
    - an empty string
    - three dots of garbage

  Build the hostile tokens with `jwt.NewWithClaims` and a raw header map, never by editing the issuer. These tests must fail until T015.
- [X] T015 Implement `TokenIssuer` (`Issue(userID string) (string, time.Time, error)`, `Verify(token string) (string, error)`) and `NewTokenIssuer(key []byte, accessTTL time.Duration) TokenIssuer` in `auth/token.go`, exactly as in plan.md *Design → Access tokens*, research R3 and R4. Add a mockgen directive. T014 must pass. Then run the check gate.

**Checkpoint**: migrations apply; tokens can be issued and verified.

---

## Phase 3: User Story 1 - Sign in as the app's user (P1) 🎯 MVP

**Goal**: `POST /v1/auth/guest` finds or creates the single user and returns a token pair (FR-001 to FR-003, FR-010 to FR-013).

**Independent test**: `make test-db` passes, including 20 concurrent sign-ins creating exactly one user; the guest handler tests pass.

- [X] T016 [US1] Test first *(DB)*: write `auth/repository_test.go` (package `auth`) with `pgtest.New(t, migrations.FS)`. Cover:
  - `FirstUser` on an empty table returns not-found
  - `CreateUser` then `FirstUser` returns that user
  - **20 goroutines each run `InTx` → `LockSingleUser` → `FirstUser` → `CreateUser` if missing; afterwards `SELECT count(*) FROM users` is 1 and every goroutine saw the same ID** (FR-002, SC-001)
  - `InsertRefreshToken` then `FindRefreshTokenForUpdate` by hash round-trips every field
  - inserting a second token with the same hash fails (data-model.md `refresh_tokens.token_hash`)
  - deleting the user deletes its tokens (`refresh_tokens.user_id` cascade)

  These tests must fail until T017.
- [X] T017 [US1] Implement `Repository` (`InTx(ctx, func(Tx) error) error` via `pgx.BeginTxFunc`) and `Tx` with `LockSingleUser` (`pg_advisory_xact_lock` with the constant from research R1, named in this file), `FirstUser` (oldest first), `CreateUser`, `InsertRefreshToken` and `FindRefreshTokenForUpdate` (`SELECT … FOR UPDATE`), plus `NewRepository(pool *pgxpool.Pool) Repository`, in `auth/repository.go`. Columns as in data-model.md `refresh_tokens.*`. pgx types don't leave this file. Add a mockgen directive covering `Repository` and `Tx`. T016 must pass. Then run the check gate and the DB gate *(DB)*.
- [X] T018 [US1] Test first: write `auth/service_test.go` (package `auth_test`), with generated `Repository`, `Tx` and `TokenIssuer` mocks inside `synctest.Test`. `InTx` mocks call the callback with the `Tx` mock. Cover:
  - `Guest` with no user calls `LockSingleUser`, then `FirstUser`, then `CreateUser`
  - with a user, it calls `LockSingleUser` and `FirstUser` but never `CreateUser`
  - every call inserts a refresh token with a new family ID (FR-003)
  - the stored hash is SHA-256 of the returned token (FR-013)
  - the returned token is 43 characters of unpadded base64url
  - `RefreshTokenExpiresAt` = now + 720h, and the access expiry is what the issuer returned
  - a transaction error returns an error and no pair

  These tests must fail until T019.
- [X] T019 [US1] Implement `Service` with `Guest` in `auth/service.go`: `NewService(repo Repository, tokens TokenIssuer, refreshTTL time.Duration, log *zap.Logger) Service`, plus unexported `newRefreshToken()` (32 bytes from `crypto/rand`, unpadded base64url) and `hashToken`. Issue the access token after the transaction commits. Log `user_id` and `family_id` at info. Add a mockgen directive. T018 must pass. Then run the check gate.
- [X] T020 [US1] Test first: write `auth/handler_test.go` (package `auth_test`). Serve requests through the route handlers returned by `NewRoutes(h, auth.Limiters{Guest: …, Refresh: …})`, with generous limiters, so the `noStore` middleware is included. Guest cases:
  - `200` with a body equal to `testdata/guest_ok.json`, compared as decoded JSON: `tokenType` `Bearer`, times in ms (contract `TokenPair`)
  - `Cache-Control: no-store` on 200, 400 and 500 (FR-052)
  - an empty body and `{}` are accepted
  - an unknown field, a body over 4 KB, and trailing data after the object each give `400 invalid_request` (FR-054)
  - a service error gives `500 internal` with nothing from the error text

  These tests must fail until T021 and T022.
- [X] T021 [P] [US1] In `auth/dto.go`, write `tokenPairResponse`, `refreshTokenRequest`, `toTokenPairResponse(TokenPair)` (times to `UnixMilli`) and `decodeJSON(w, r, dst) error` (`http.MaxBytesReader` at 4096, `DisallowUnknownFields`, rejecting trailing data, treating an empty body as `{}`), as in plan.md *Handlers, DTOs and routes*. Then run the check gate.
- [X] T022 [US1] Replace the placeholder in `auth/handler.go` with `NewHandler(svc Service, log *zap.Logger) Handler` and `CreateGuest`. In `auth/routes.go`, add `type Limiters struct{ Guest, Refresh middleware.RateLimiter }`, an unexported `noStore` middleware, and `NewRoutes(h Handler, l Limiters) []httpx.Route` with `POST /v1/auth/guest` → `Chain(CreateGuest, noStore, l.Guest.Limit)`. T020 must pass. Then run the check gate.

**Checkpoint**: sign-in works in tests, end to end from the handler to Postgres.

---

## Phase 4: User Story 2 - Use protected features with the access token (P1)

**Goal**: `RequireAuth` and `UserID` in `pkg/middleware` (FR-020 to FR-023). Needs only T015, so it can run in parallel with Phase 3.

**Independent test**: `go test ./pkg/middleware/` passes the auth tests.

- [X] T023 [P] [US2] Test first: write `pkg/middleware/auth_test.go` with a stub `Verifier`. Cover:
  - with no header, a `Basic` scheme, `Bearer` with nothing after it, two `Authorization` headers, or a verifier error: status 401, `WWW-Authenticate` (`Bearer` when the header is missing, `Bearer error="invalid_token"` otherwise), the shared error shape with code `unauthorized`, the same message in every case, and the next handler not called
  - `bearer` in lower case is accepted
  - on success, the next handler runs and `UserID(r.Context())` returns the verifier's ID
  - `UserID` on a plain context returns `"", false`
  - a `userId` query parameter is ignored (FR-022)

  These tests must fail until T024.
- [X] T024 [US2] Implement `Verifier`, `RequireAuth(v Verifier) Middleware` and `UserID(ctx) (string, bool)` in `pkg/middleware/auth.go`, with an unexported context key type, as in plan.md *Design → Middleware*. Import nothing from `services/`. T023 must pass. Then run the check gate.

**Checkpoint**: protected routes can be wired, which unblocks feature 002's T023 together with a watchlist reader.

---

## Phase 5: User Story 3 - Stay signed in (P2)

**Goal**: `POST /v1/auth/refresh` rotates a valid refresh token (FR-030, FR-031).

**Independent test**: refresh service and handler tests pass; `make test-db` passes the row-lock test.

- [X] T025 [US3] Test first *(DB)*: add to `auth/repository_test.go`:
  - `MarkRefreshTokenUsed` sets `used_at` (data-model.md `refresh_tokens.used_at`)
  - two transactions call `FindRefreshTokenForUpdate` on the same hash; the first marks it used and commits; the second, which was blocked until then, sees `UsedAt` set. Use channels to order the steps, not sleeps

  These tests must fail until T026.
- [X] T026 [US3] Add `MarkRefreshTokenUsed(ctx, id string, at time.Time) error` to `Tx` in `auth/repository.go`. T025 must pass. Then run the check gate and the DB gate *(DB)*.
- [X] T027 [US3] Test first: add to `auth/service_test.go`, in `synctest.Test`:
  - a valid token marks the old row used and inserts a new one in the **same** family, expiring now + 720h
  - an unknown hash returns `ErrInvalidRefreshToken` and writes nothing
  - a token whose `expires_at` has passed (`time.Sleep` past the TTL) returns `ErrInvalidRefreshToken` and writes nothing
  - a token that is both expired and used returns `ErrInvalidRefreshToken`, not reused (data-model.md *Refresh token states*)

  These tests must fail until T028.
- [X] T028 [US3] Implement `Refresh` in `auth/service.go` for the valid, unknown and expired paths. For a used or revoked token, return `ErrRefreshTokenReused` for now; T034 adds the revocation. Log `user_id` and `family_id` on success. T027 must pass. Then run the check gate.
- [X] T029 [US3] Test first: add refresh cases to `auth/handler_test.go`:
  - `200` with a body equal to `testdata/refresh_ok.json`
  - `no-store`
  - a missing or empty `refreshToken`, or an unknown field, gives `400 invalid_request`
  - `ErrInvalidRefreshToken` gives `401 invalid_refresh_token`
  - with `Limiters.Refresh` at a burst of 1, the second call is `429`, and guest calls are unaffected (separate budgets, research R8)

  These tests must fail until T030.
- [X] T030 [US3] Add `Refresh` to `auth/handler.go`, with error mapping for `ErrInvalidRefreshToken` only, and the route `POST /v1/auth/refresh` → `Chain(Refresh, noStore, l.Refresh.Limit)` in `auth/routes.go`. T029 must pass. Then run the check gate.

---

## Phase 6: User Story 4 - Stop a stolen refresh token (P2)

**Goal**: reusing a refresh token revokes its family, and the revocation is kept (FR-032, FR-033).

**Independent test**: the reuse service, repository and handler tests pass.

- [X] T031 [US4] Test first *(DB)*: add to `auth/repository_test.go`:
  - `RevokeFamily` sets `revoked_at` on every row of that family and on no other family's rows
  - a row already revoked keeps its original `revoked_at` (data-model.md `refresh_tokens.revoked_at`)

  These tests must fail until T032.
- [X] T032 [US4] Add `RevokeFamily(ctx, familyID string, at time.Time) error` (`UPDATE … WHERE family_id = $1 AND revoked_at IS NULL`) to `Tx` in `auth/repository.go`. T031 must pass. Then run the check gate and the DB gate *(DB)*.
- [X] T033 [US4] Test first: add to `auth/service_test.go`:
  - for a used token and for a revoked token: `RevokeFamily` is called with that token's family only; **the callback passed to `InTx` returns `nil`**, so the revocation commits (research R6); `Refresh` returns `ErrRefreshTokenReused`; a `warn` log carries `family_id` (use `zaptest/observer`) and no token
  - `RevokeFamily` failing returns that error, not `ErrRefreshTokenReused`

  These tests must fail until T034.
- [X] T034 [US4] Implement the reuse branch of `Refresh` in `auth/service.go`: record the outcome in a variable, return `nil` from the callback, and return `ErrRefreshTokenReused` after `InTx`. T033 must pass. Then run the check gate.
- [X] T035 [US4] Test first: add to `auth/handler_test.go`: `ErrRefreshTokenReused` gives `401 refresh_token_reused` with `no-store`. This test must fail until T036.
- [X] T036 [US4] Map `ErrRefreshTokenReused` in `auth/handler.go`. T035 must pass. Then run the check gate.

---

## Phase 7: User Story 5 - Sign out (P3)

**Goal**: `POST /v1/auth/logout` ends the session and responds the same way whatever the token (FR-040, FR-041).

**Independent test**: the logout service and handler tests pass.

- [X] T037 [US5] Test first: add to `auth/service_test.go`:
  - a known token calls `RevokeFamily` for its family and returns `nil`
  - an unknown token returns `nil` with no `RevokeFamily` call
  - an expired or already revoked token still revokes (harmless) and returns `nil`
  - a database error is returned

  These tests must fail until T038.
- [X] T038 [US5] Implement `Logout` in `auth/service.go`, using `FindRefreshTokenForUpdate` and `RevokeFamily` in one transaction. Log `family_id` only when found. T037 must pass. Then run the check gate.
- [X] T039 [US5] Test first: add logout cases to `auth/handler_test.go`:
  - `204` with an empty body, whether the service found the token or not
  - `no-store`
  - a missing `refreshToken` gives `400 invalid_request`
  - a service error gives `500 internal`
  - logout shares `Limiters.Refresh` with refresh (burst 1: refresh, then logout, gives `429`)

  These tests must fail until T040.
- [X] T040 [US5] Add `Logout` to `auth/handler.go` and the route `POST /v1/auth/logout` → `Chain(Logout, noStore, l.Refresh.Limit)` to `auth/routes.go`. T039 must pass. Then run the check gate.

---

## Phase 8: Wiring

No tests (constitution IV: wiring); quickstart checks it.

- [X] T041 In `auth/module.go`, provide `NewRepository`, `NewTokenIssuer` (from `config.Config`), `NewService` (with `cfg.RefreshTokenTTL`), `NewHandler` and `NewRoutes` with `fx.ResultTags(`group:"routes,flatten"`)`. Under `fx.Private`, provide `Limiters{Guest: newGuestLimiter(cfg), Refresh: newRefreshLimiter(cfg)}`. Export `TokenIssuer` so `app.go` can bind it. Then run the check gate.
- [X] T042 In `services/trading/internal/app/app.go`: add `postgres.Module` (config from `cfg.DatabaseURL`); add `fx.Invoke(func(lc fx.Lifecycle, cfg config.Config) { OnStart: postgres.Migrate(ctx, cfg.DatabaseURL, migrations.FS) })` **before** `fx.Invoke(httpx.RunServer)`; and bind `fx.Provide(func(t auth.TokenIssuer) middleware.Verifier { return t })` (go-conventions §5). Then run the check gate, then `docker compose up -d --wait postgres && make run`, and check quickstart §2's startup rows.

---

## Phase 9: Polish and cross-cutting

- [X] T043 [P] Update `../specs/00-architecture.md`:
  - §5: a single user found or created by `POST /v1/auth/guest`; a 15-minute access token and a 30-day sliding refresh token with rotation, reuse detection and logout; the accepted risk; remove the 90-day lifetime and "each install gets its own"
  - §6: the guest, refresh and logout rows marked Built, with a link to `003-guest-auth/contracts/auth.openapi.yaml`; the error codes `unauthorized`, `invalid_request`, `invalid_refresh_token`, `refresh_token_reused`
  - §9: add `refresh_tokens`, and mark the model Built
  - §12: move the database URL and signing key to Built, and add `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`, `REFRESH_RATE_PER_MINUTE` and `REFRESH_RATE_BURST`

  Constitution workflow 3. Docs only, so no gate.
- [X] T044 Final check, from `backend-service/`: `make generate`, `gofmt -l .` (must print nothing), `make vet`, `make build`, `make test`, then `make test-db`. Then review against the constitution:
  - `grep -rn 'zap\.' services/trading/internal/auth pkg/middleware pkg/postgres` shows no token, hash, header, body or key fields
  - `pkg/` imports nothing from `services/`
  - pgx and jwt types appear only in `auth/repository.go`, `auth/token.go`, `pkg/postgres` and tests
  - every mock is generated
- [ ] T045 Run quickstart.md §3 (manual scenarios 1–11) against a running server and record the results for the pull request.

---

## Dependencies and execution order

### Phases

- **Setup (T001–T004)**: T001 first; then T002, T003 and T004 in parallel.
- **Foundational (T005–T015)**: T005–T007 in parallel → T008. T009 ∥ T010 → T011 → T012. T013 ∥ (T014 → T015). Blocks every story.
- **US1 (T016–T022)** and **US2 (T023–T024)**: both start after Foundational and can run in parallel.
- **US3 (T025–T030)**: after US1, because it extends the same repository, service, handler and routes.
- **US4 (T031–T036)**: after US3.
- **US5 (T037–T040)**: after US4, because it uses `RevokeFamily`.
- **Wiring (T041–T042)**: after US5.
- **Polish**: T043 at any time; T044 after Wiring; T045 last.

### Task dependencies

| Task | Needs |
|---|---|
| T008 | T005–T007 |
| T011 | T008, T009, T010 |
| T012 | T011 |
| T015 | T013, T014 |
| T017 | T012, T013, T016 |
| T019 | T015, T017, T018 |
| T022 | T019, T020, T021 |
| T024 | T015 (for the `Verify` signature), T023 |
| T026 → T028 → T030 | each needs its test task (T025, T027, T029) |
| T032 → T034 → T036 | each needs its test task (T031, T033, T035) |
| T038 → T040 | each needs its test task (T037, T039) |
| T042 | T041 |

### Parallel opportunities

- T002 ∥ T003 ∥ T004
- T005 ∥ T006 ∥ T007; T009 ∥ T010; T013 alongside T014
- US1 ∥ US2 after Foundational (different packages)
- T021 alongside T020
- T043 at any time

## Parallel example: after Foundational

```text
Developer A (US1):  T016 → T017 → T018 → T019 → T020 + T021 → T022
Developer B (US2):  T023 → T024
```

## Implementation strategy

1. **MVP**: Setup, Foundational, US1 and US2. The app can sign in, and protected routes can check tokens, which is everything feature 002 needs from auth.
2. **Then**: US3 (refresh), US4 (reuse), US5 (logout), in that order.
3. **Wiring, docs, final check, manual run.** Commits only with the owner's approval (constitution workflow 6).
