# Implementation plan: 004 Watchlist

**Branch**: `004-watchlist` | **Date**: 2026-12-18 | **Spec**: [`spec.md`](./spec.md)

**Inputs**: [`spec.md`](./spec.md), `backend-service/.specify/memory/constitution.md`, [`../00-architecture.md`](../00-architecture.md) §6 and §9, [`../go-conventions.md`](../go-conventions.md), and the patterns built in feature 003.

## Summary

The signed-in user can list, add and remove symbols in their watchlist, at most 24, with every success returning the whole list. It is a small CRUD feature in `services/trading/internal/watchlist`, layered handler → service → repository, behind feature 003's `RequireAuth`. It reuses the `watchlist_items` table from migration `000002`; no schema change. The 24 limit holds under concurrency through a per-user row lock (research R1). The service also offers `Symbols` for feature 002's home list.

## Technical context

| Item | Value |
|---|---|
| Language | Go 1.27.5, module `github.com/CypherZox/sarwa_mini_trading/backend-service` |
| HTTP | `net/http` `ServeMux` patterns; symbol from `r.PathValue("symbol")` |
| Storage | Postgres via `pgx/v5` `pgxpool` (feature 003); table `watchlist_items` (migration 000002) |
| Auth | `middleware.RequireAuth(middleware.Verifier)` and `middleware.UserID(ctx)` (feature 003) |
| DI | Uber Fx; routes join `group:"routes,flatten"` |
| Tests | Unit tests in `make test`; Postgres tests through `pgtest.New` in `make test-db`; mocks with `go tool mockgen` |
| Performance | SC-007: 95% within 300 ms. Each request is at most three small indexed statements on ≤ 24 rows |
| Scale | One user in practice (feature 003); queries are still scoped by `user_id` |

### New dependencies (constitution VIII)

None.

## Constitution check

| Principle | Result |
|---|---|
| I. Layered design | Pass, with one documented choice. The handler reads the path and maps errors. The service validates and normalises symbols, owns `MaxItems`, and returns the list after a change. The repository runs SQL. It enforces the limit inside its locked transaction because the check and the insert must share the lock; the limit's value comes from the service (research R2) |
| II. Interfaces, constructors, Fx | Pass. `Repository` and `Service` are interfaces with private structs and `NewX`; `watchlist.Module`; no package-level mutable state; mocks generated |
| III. Provider code in `sdk/` | Pass. No provider calls. `pkg/` gains `NoStore` and still imports nothing from `services/` |
| IV. Focused tests | Pass. Tests for symbol rules, service error paths, handlers, and Postgres behaviour including concurrency and user isolation. None for wiring, DTOs or `Module` |
| V. Security | Pass. Every route behind `RequireAuth`; the user comes only from `middleware.UserID` (FR-051); every query filters by that user (FR-052); authenticated routes need no rate limit; no secrets added |
| VI. Shared middleware and errors | Pass. `httpx.WriteError` shape; `no-store` through the shared `middleware.NoStore` (research R7); logs carry `user_id` and `symbol` only |
| VII. Live data rules | Not applicable |
| VIII. Simplicity | Pass. No new dependency, no migration, one lock |
| Workflow 3 (contract changes update the architecture spec) | Planned: 00-architecture §6 and §9 (order of work, step 8) |

Re-checked after design: still passes.

## Project structure

### Documentation (`specs/004-watchlist/`)

```text
spec.md  plan.md  research.md  data-model.md  quickstart.md
contracts/watchlist.openapi.yaml
checklists/requirements.md
tasks.md                         (from /speckit-tasks)
```

### Source (`backend-service/`)

```text
pkg/middleware/
  nostore.go                   NEW   NoStore middleware, moved from auth (research R7)
  nostore_test.go              NEW   header set on success and error
services/trading/internal/auth/
  routes.go                    EDIT  use middleware.NoStore; delete the local noStore
services/trading/internal/watchlist/
  model.go                     EDIT  Item, MaxItems, ErrInvalidSymbol, ErrWatchlistFull, ErrUserNotFound
  repository.go                EDIT  Repository: List, Add, Remove (pgx stays here)
  repository_test.go           NEW   Postgres tests (pgtest)
  service.go                   EDIT  Service: List, Add, Remove, Symbols; NormalizeSymbol
  service_test.go              NEW   generated Repository mock
  dto.go                       NEW   listResponse, itemResponse, toListResponse
  handler.go                   EDIT  List, Add, Remove
  handler_test.go              EDIT  real routes + stub verifier + generated Service mock
  routes.go                    EDIT  NewRoutes(h Handler, v middleware.Verifier) []httpx.Route
  module.go                    EDIT  fx.Module("watchlist", …)
  testdata/list.json           NEW   expected response for the shape test
  mocks/                       GEN   *_mock.go
services/trading/internal/app/
  app.go                       EDIT  register watchlist.Module
```

## Design

### Repository (`watchlist/repository.go`)

```go
type Repository interface {
    List(ctx context.Context, userID string) ([]Item, error)
    Add(ctx context.Context, userID, symbol string, max int) error // ErrWatchlistFull, ErrUserNotFound
    Remove(ctx context.Context, userID, symbol string) error
}
```

| Method | SQL |
|---|---|
| `List` | `SELECT symbol, created_at FROM watchlist_items WHERE user_id = $1 ORDER BY created_at DESC, symbol ASC` |
| `Add` | In `pgx.BeginTxFunc`: `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE` (no row: `ErrUserNotFound`) → `SELECT count(*), coalesce(bool_or(symbol = $2), false) FROM watchlist_items WHERE user_id = $1` → if `count >= max` and not present: `ErrWatchlistFull`, rolled back → else `INSERT … VALUES ($1, $2) ON CONFLICT (user_id, symbol) DO NOTHING` |
| `Remove` | `DELETE FROM watchlist_items WHERE user_id = $1 AND symbol = $2` |

Why the lock is on the `users` row with `FOR NO KEY UPDATE`, and not an advisory lock: research R1.

### Service (`watchlist/service.go`)

```go
const MaxItems = 24

type Service interface {
    List(ctx, userID string) ([]Item, error)
    Add(ctx, userID, symbol string) ([]Item, error)    // ErrInvalidSymbol, ErrWatchlistFull, ErrUserNotFound
    Remove(ctx, userID, symbol string) ([]Item, error) // ErrInvalidSymbol
    Symbols(ctx, userID string) ([]string, error)       // for instruments.WatchlistReader
}

func NormalizeSymbol(s string) (string, error) // pure; research R5
```

- `Add` and `Remove` normalise first and return `ErrInvalidSymbol` without touching the repository. After the change they return `List` (research R4).
- `Symbols` maps `List` to symbols, newest first, capped at `MaxItems`.

### Handlers, DTOs and routes

| Route | Handler | Success | Errors |
|---|---|---|---|
| `GET /v1/watchlist` | `List` | 200 list | 401, 500 |
| `PUT /v1/watchlist/{symbol}` | `Add` | 200 list | 400 `invalid_symbol`, 401, 409 `watchlist_full`, 500 |
| `DELETE /v1/watchlist/{symbol}` | `Remove` | 200 list | 400 `invalid_symbol`, 401, 500 |

- Each route is `middleware.Chain(handler, middleware.NoStore, middleware.RequireAuth(v))`. `NoStore` runs first, so `401`s are marked too.
- The user comes from `middleware.UserID(r.Context())`. Its absence means a wiring bug and gives `500 internal`.
- Error codes and messages: research R6. `ErrUserNotFound` gives `401 unauthorized`.
- `toListResponse` always builds a non-nil slice, so an empty watchlist is `{"items":[]}`, never `null`. `addedAt` is `UnixMilli`.
- No request body is read.
- Logs: `error` for 500s with `user_id` and the error; never headers or tokens.

### Fx (`watchlist/module.go`, `app/app.go`)

`watchlist.Module` provides `NewRepository`, `NewService`, `NewHandler` and `NewRoutes` (tagged `group:"routes,flatten"`). `app.go` adds `watchlist.Module`. `middleware.Verifier` and `*pgxpool.Pool` already exist from feature 003. Binding `watchlist.Service` to `instruments.WatchlistReader` is feature 002's wiring (research R9).

## Testing

| Layer | What is tested | Where |
|---|---|---|
| Symbols | Valid: `AAPL`, `brk.b` → `BRK.B`, `BTC-USD`, 1 and 15 characters. Invalid: `""`, 16 characters, `AA PL`, `$AAPL`, `/`, `.`, `..`, `ÄPPLE`, `ß` | `service_test.go` (table test of `NormalizeSymbol`) |
| Service | Invalid symbol never reaches the repository; `Add`/`Remove` return the list from `List`; repository errors pass through unchanged (`errors.Is`); `Symbols` returns symbols only, in order, at most 24 | `service_test.go`, generated mock |
| Postgres | Newest first, with explicit `created_at`; add is idempotent and keeps `created_at`; remove is idempotent; 24 then a new 25th → `ErrWatchlistFull` and still 24 rows; re-adding an existing symbol at 24 succeeds; **25 concurrent adds of different symbols on an empty list → exactly 24 rows and exactly one `ErrWatchlistFull`**; two users: each sees and removes only their own rows; `Add` for a missing user → `ErrUserNotFound` | `repository_test.go`, `make test-db` |
| Handlers | Status codes, error codes and messages; body equals `testdata/list.json`; `[]` when empty; the service's normalised result is returned; no token → 401 without calling the service; `?userId=` ignored; `no-store` on 200, 400, 401, 409 and 500 | `handler_test.go` |
| Middleware | `NoStore` sets the header | `pkg/middleware/nostore_test.go` |

After writing the concurrency test, it is run once with the lock removed to show that it fails (as in feature 003).

## Order of work

1. `pkg/middleware.NoStore` (test first), and switch `auth/routes.go` to it.
2. `model.go` types and sentinels.
3. `NormalizeSymbol` (test first).
4. Repository and its Postgres tests (test first, `make test-db`).
5. Service (test first, generated mocks).
6. DTOs, handlers and routes (test first).
7. Fx: `watchlist/module.go` and `app.go`; `make run` starts.
8. Update `../00-architecture.md` §6 (the three watchlist routes Built, with `400 invalid_symbol` and `409 watchlist_full`, contract link) and §9 (data model Built; note the 24 limit and the per-user lock).
9. Add a note to `../002-home-list/tasks.md` that its watchlist dependency is ready: `watchlist.Service.Symbols` satisfies `instruments.WatchlistReader`, so T023–T025 are no longer blocked on the watchlist. Also note that 002's `spec.md` FR-020 points at feature 003, though the rule now lives in feature 004.
10. Final check: `make generate`, `gofmt -l .` (prints nothing), `make vet`, `make build`, `make test`, `make test-db`; then quickstart §2.

## Risks

| Risk | Mitigation |
|---|---|
| The limit is broken under concurrency | Row lock (research R1), the 25-concurrent-adds test, and a run with the lock removed to show the test fails |
| Two features' locks on `users` block each other | `FOR NO KEY UPDATE` doesn't conflict with the `KEY SHARE` locks of foreign-key inserts; feature 003 uses an advisory lock, not a row lock |
| Moving `noStore` changes auth behaviour | Auth handler tests already assert `no-store` on every route |
| Ordering tests flake on equal `now()` values | Explicit `created_at` in those tests (research R10) |

## Complexity tracking

No violations to justify.

## Gaps

- **Spec edge case "a symbol made only of dots is refused as invalid":** the router redirects `/v1/watchlist/.` and `/..` before the handler runs (research R5), so the client gets a `307` redirect, not `400 invalid_symbol`. Either reword that edge case to "can't be added", or accept the `307`. The validator still refuses dot-only symbols.
- **SC-007's "target deployment"** is undefined, as in feature 003.
