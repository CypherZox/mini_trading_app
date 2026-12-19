---
description: "Task list for feature 004: watchlist"
---

# Tasks: 004 Watchlist

**Input**: [`plan.md`](./plan.md), [`spec.md`](./spec.md), [`research.md`](./research.md), [`data-model.md`](./data-model.md), [`contracts/watchlist.openapi.yaml`](./contracts/watchlist.openapi.yaml), [`quickstart.md`](./quickstart.md), `backend-service/.specify/memory/constitution.md` and [`../go-conventions.md`](../go-conventions.md)

**Tests**: Requested, test first. Constitution IV: tests cover logic, handlers and Postgres behaviour; no tests for model types, DTOs or wiring.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel with other [P] tasks in the same phase (different files, no dependency between them)
- **[US1]–[US4]**: user stories from spec.md
- **(DB)**: a Postgres task; also runs `make test-db`

## Conventions

- Paths are relative to `backend-service/`. `watchlist/` means `services/trading/internal/watchlist/`.
- **Check gate**, run from `backend-service/` at the end of every implementation task. Fix the code until every step passes:
  1. `make generate`
  2. `gofmt -l .`, which must print nothing
  3. `make vet`
  4. `make build`
  5. `make test`
- **DB gate**: *(DB)* tasks also run `make test-db`.
- **Test-first tasks** must fail for the expected reason before the matching implementation. Don't run the check gate after them, because Go won't compile a test that refers to missing code.
- **Mocks**: `//go:generate go tool mockgen -source=<file>.go -destination=mocks/<file>_mock.go -package=mocks`.
- **Test names** describe behaviour, with an `// FR-xxx` or `// SC-xxx` comment (go-conventions).
- **Postgres tests** use `pgtest.New(t, migrations.FS)` and explicit `created_at` values for ordering (research R10). They don't use `synctest`.
- **Logging**: `user_id`, `symbol` and errors only; never a header or token.
- **Explanations**: after each task, explain the change to the project owner on its own terms: why it was made, the idea behind it, and any effect on the React Native client (constitution workflow 5).

---

## Phase 1: Setup

None. No new dependency, no migration (plan *New dependencies*, data-model.md).

---

## Phase 2: Foundational

**⚠️ No user story can start until this phase is complete.**

- [X] T001 [P] Write `watchlist/model.go`: `Item{Symbol string; AddedAt time.Time}`, `const MaxItems = 24`, and the sentinels `ErrInvalidSymbol`, `ErrWatchlistFull` and `ErrUserNotFound` (research R8), as in data-model.md *Domain types*. No test. Then run the check gate.
- [X] T002 [P] Test first: write `pkg/middleware/nostore_test.go`. `NoStore` sets `Cache-Control: no-store` before the next handler runs, so the header is present whether the next handler writes 200 or an error. It must fail until T003.
- [X] T003 Implement `NoStore` in `pkg/middleware/nostore.go` (research R7). In `services/trading/internal/auth/routes.go`, replace the local `noStore` with `middleware.NoStore` and delete the local function. T002 must pass, and so must every auth handler test that checks `no-store`. Then run the check gate.
- [X] T004 [P] Test first: write a table test of `watchlist.NormalizeSymbol` in `watchlist/service_test.go` (package `watchlist_test`) // FR-030, FR-031. Cover:
  - valid, with their normalised form: `AAPL`, `brk.b` → `BRK.B`, `BTC-USD`, `A` (1 character), 15 characters
  - invalid, each returning `ErrInvalidSymbol`: `""`, 16 characters, `AA PL`, `$AAPL`, `/`, `a/b`, `.`, `..`, `ÄPPLE`, `ß`, a tab

  It must fail until T005.
- [X] T005 Implement `NormalizeSymbol(s string) (string, error)` in `watchlist/service.go`, as in research R5 and data-model.md `watchlist_items.symbol`: check the raw input against `^[A-Za-z0-9.-]{1,15}$`, refuse dot-only symbols, then upper-case it. T004 must pass. Then run the check gate.

**Checkpoint**: the shared `NoStore` and the symbol rule exist.

---

## Phase 3: User Story 1 - See my watchlist (P1) 🎯 MVP

**Goal**: `GET /v1/watchlist` returns the user's symbols, newest first (FR-001, FR-002, FR-040, FR-050–FR-053).

**Independent test**: with rows inserted directly, the repository, service and handler tests for listing pass.

- [X] T006 [US1] Test first *(DB)*: write `watchlist/repository_test.go` (package `watchlist`) with `pgtest.New`. Insert users and rows directly through the pool, with explicit `created_at`. Cover:
  - `List` returns symbols newest first, ties broken by symbol ascending (data-model.md `watchlist_items.created_at`)
  - an empty watchlist returns no items and no error // FR-002
  - with two users, each `List` returns only that user's rows // FR-052, SC-005

  It must fail until T007.
- [X] T007 [US1] Implement `Repository` (`List` only for now) and `NewRepository(pool *pgxpool.Pool) Repository` in `watchlist/repository.go`, with the SQL from plan.md *Design → Repository*. pgx types stay in this file. Add a mockgen directive. T006 must pass. Then run the check gate and the DB gate *(DB)*.
- [X] T008 [US1] Test first: add to `watchlist/service_test.go`, with the generated `Repository` mock. `List` returns the repository's items unchanged, and a repository error passes through (`errors.Is`). It must fail until T009.
- [X] T009 [US1] Implement `Service` (`List` only for now) and `NewService(repo Repository) Service` in `watchlist/service.go`. Add a mockgen directive. T008 must pass. Then run the check gate.
- [X] T010 [US1] Test first: replace `watchlist/handler_test.go` (package `watchlist_test`). Serve requests through `NewRoutes(NewHandler(svc, zap.NewNop()), stubVerifier)` on a `ServeMux`, so `NoStore` and `RequireAuth` run. Cover:
  - `GET /v1/watchlist` with a valid token: `200`, body equal to `testdata/list.json` (compared as decoded JSON) // FR-001
  - an empty watchlist gives `{"items":[]}`, not `null` // FR-002
  - no token: `401 unauthorized`, and the service is never called // FR-050
  - `?userId=other` is ignored: the service receives the token's user // FR-051
  - a service error gives `500 internal` without the error text
  - `Cache-Control: no-store` on 200, 401 and 500 // FR-053

  It must fail until T011 and T012.
- [X] T011 [P] [US1] Write `watchlist/dto.go`: `listResponse{Items []itemResponse}`, `itemResponse{Symbol string; AddedAt int64}` and `toListResponse([]Item)`, which always makes a non-nil slice and uses `UnixMilli`. Also write `watchlist/testdata/list.json` to match the contract's `Watchlist` example. Then run the check gate.
- [X] T012 [US1] Replace the placeholders in `watchlist/handler.go` with `NewHandler(svc Service, log *zap.Logger) Handler` and `List`, using `middleware.UserID` (missing gives `500 internal`). Replace `watchlist/routes.go` with `NewRoutes(h Handler, v middleware.Verifier) []httpx.Route` and `GET /v1/watchlist` → `Chain(List, middleware.NoStore, middleware.RequireAuth(v))`. T010 must pass. Then run the check gate.

**Checkpoint**: listing works through the handler; the list is empty until US2.

---

## Phase 4: User Story 2 - Add a symbol (P1)

**Goal**: `PUT /v1/watchlist/{symbol}` adds a symbol, at most 24, safely under concurrency (FR-010–FR-014, FR-030–FR-032, FR-041).

**Independent test**: `make test-db` passes, including 25 concurrent adds leaving exactly 24 rows; the add service and handler tests pass.

- [X] T013 [US2] Test first *(DB)*: add to `watchlist/repository_test.go`. Cover:
  - adding a symbol twice keeps one row and the original `created_at` // FR-011
  - 24 adds, then a new 25th → `ErrWatchlistFull`, and still 24 rows // FR-012
  - at 24, re-adding a symbol already there succeeds // FR-013
  - **25 goroutines add 25 different symbols to an empty watchlist at once → exactly 24 rows and exactly one `ErrWatchlistFull`** // FR-014, SC-001
  - user B with 24 symbols doesn't stop user A from adding, and A's add never appears in B's list // FR-052
  - `Add` for a user ID with no `users` row → `ErrUserNotFound` // research R8

  It must fail until T014.
- [X] T014 [US2] Implement `Add(ctx, userID, symbol string, max int) error` in `watchlist/repository.go`, as in plan.md *Design → Repository* and research R1: `pgx.BeginTxFunc`; lock the user row with `FOR NO KEY UPDATE` (no row → `ErrUserNotFound`); count and check presence in one query; return `ErrWatchlistFull` when `count >= max` and the symbol is new; otherwise `INSERT … ON CONFLICT (user_id, symbol) DO NOTHING`. T013 must pass. Then run it once with the lock statement removed and confirm the concurrency test fails, then restore it. Then run the check gate and the DB gate *(DB)*.
- [X] T015 [US2] Test first: add to `watchlist/service_test.go`:
  - an invalid symbol returns `ErrInvalidSymbol`, and the repository is never called // FR-030
  - `aapl` reaches `repo.Add` as `AAPL` with `MaxItems` // FR-031
  - after a successful add, the result is what `List` returns // FR-040
  - `ErrWatchlistFull` and `ErrUserNotFound` from the repository pass through (`errors.Is`), and `List` isn't called

  It must fail until T016.
- [X] T016 [US2] Add `Add(ctx, userID, symbol string) ([]Item, error)` to `Service` in `watchlist/service.go`. T015 must pass. Then run the check gate.
- [X] T017 [US2] Test first: add to `watchlist/handler_test.go`:
  - `PUT /v1/watchlist/brk.b`: the service receives `brk.b` from the path, and the `200` body is the service's list
  - `ErrInvalidSymbol` → `400 invalid_symbol` with the message from research R6
  - `ErrWatchlistFull` → `409 watchlist_full` with the message from research R6 (it mentions 24) // FR-012
  - `ErrUserNotFound` → `401 unauthorized`
  - `no-store` on 400 and 409

  It must fail until T018.
- [X] T018 [US2] Add `Add` to `watchlist/handler.go` (symbol from `r.PathValue("symbol")`; error mapping from research R6), and the route `PUT /v1/watchlist/{symbol}` to `watchlist/routes.go`. T017 must pass. Then run the check gate.

**Checkpoint**: the watchlist can be filled to 24 and no further.

---

## Phase 5: User Story 3 - Remove a symbol (P2)

**Goal**: `DELETE /v1/watchlist/{symbol}` removes a symbol; a missing one is a no-op (FR-020, FR-021).

**Independent test**: the remove repository, service and handler tests pass.

- [X] T019 [US3] Test first *(DB)*: add to `watchlist/repository_test.go`:
  - removing a saved symbol deletes only that row
  - removing it again succeeds and changes nothing // FR-021
  - removing user A's symbol through user B's ID leaves A's row in place // FR-052

  It must fail until T020.
- [X] T020 [US3] Implement `Remove(ctx, userID, symbol string) error` in `watchlist/repository.go`. T019 must pass. Then run the check gate and the DB gate *(DB)*.
- [X] T021 [US3] Test first: add to `watchlist/service_test.go`:
  - an invalid symbol returns `ErrInvalidSymbol` without calling the repository
  - `msft` reaches `repo.Remove` as `MSFT`, and the result is what `List` returns
  - a repository error passes through

  It must fail until T022.
- [X] T022 [US3] Add `Remove(ctx, userID, symbol string) ([]Item, error)` to `Service` in `watchlist/service.go`. T021 must pass. Then run the check gate.
- [X] T023 [US3] Test first: add to `watchlist/handler_test.go`:
  - `DELETE /v1/watchlist/msft` → `200` with the service's list
  - `ErrInvalidSymbol` → `400 invalid_symbol`
  - a service error → `500 internal`

  It must fail until T024.
- [X] T024 [US3] Add `Remove` to `watchlist/handler.go`, and the route `DELETE /v1/watchlist/{symbol}` to `watchlist/routes.go`. T023 must pass. Then run the check gate.

---

## Phase 6: User Story 4 - Home list shows my watchlist (P2)

**Goal**: `Symbols` gives feature 002 the user's symbols, newest first, at most 24 (FR-060).

**Independent test**: the `Symbols` service test passes; wiring it into the home list is 002's T023–T025.

- [X] T025 [US4] Test first: add to `watchlist/service_test.go`:
  - `Symbols` returns symbols only, in `List` order // FR-060, SC-006
  - it returns at most `MaxItems`, even if the repository returns more
  - a repository error passes through

  It must fail until T026.
- [X] T026 [US4] Add `Symbols(ctx, userID string) ([]string, error)` to `Service` in `watchlist/service.go`. Its signature must match `instruments.WatchlistReader` exactly (research R9). T025 must pass. Then run the check gate.

---

## Phase 7: Wiring

No tests (constitution IV: wiring).

- [X] T027 Write `watchlist/module.go` with `Module = fx.Module("watchlist", …)` providing `NewRepository`, `NewService`, `NewHandler` and `fx.Annotate(NewRoutes, fx.ResultTags(`group:"routes,flatten"`))`, and add `watchlist.Module` to `services/trading/internal/app/app.go`. Then run the check gate, start the compose Postgres and `make run`, confirm it starts without Fx errors, and run quickstart.md §2 rows 1–2.

---

## Phase 8: Polish and cross-cutting

- [X] T028 [P] Check that `contracts/watchlist.openapi.yaml` matches the handler responses:
  - `testdata/list.json` fits the `Watchlist` schema
  - every status and error code the handler can return is listed for its route
  - the example messages equal the handler's message constants

  go-conventions forbids editing a contract during implementation. If anything differs, stop and ask the owner which side to change.
- [X] T029 [P] Update `../specs/00-architecture.md`. Docs only, so no gate (constitution workflow 3):
  - §6: the three watchlist rows marked Built, with a link to `004-watchlist/contracts/watchlist.openapi.yaml`, and the codes `invalid_symbol` (400) and `watchlist_full` (409)
  - §9: data model marked Built; note the 24-item limit, enforced per user under a row lock
- [X] T030 [P] Add a "Dependency status" note at the top of `../specs/002-home-list/tasks.md`: the watchlist dependency is ready, because `watchlist.Service.Symbols` satisfies `instruments.WatchlistReader`, and T023–T025 are no longer blocked on it. Also say that 002's `spec.md` FR-020 points at feature 003, though the rule now lives in feature 004. Don't edit 002's spec, plan or contracts.
- [X] T031 Final gate, from `backend-service/`: `make generate`, `gofmt -l .` (must print nothing), `make vet`, `make build`, `make test`, `make test-db`. Then review against the constitution:
  - every watchlist query filters by `user_id`
  - pgx appears only in `watchlist/repository.go` and tests
  - `pkg/` imports nothing from `services/`
  - every mock is generated
- [X] T032 Run quickstart.md §2 (rows 1–15) against a running server and record the results for the pull request.

---

## Dependencies and execution order

### Phases

- **Foundational (T001–T005)**: T001, T002 and T004 in parallel; T003 after T002; T005 after T004. Blocks every story.
- **US1 (T006–T012)**: after Foundational.
- **US2 (T013–T018)**, **US3 (T019–T024)**, **US4 (T025–T026)**: after US1, because they extend the same files (`repository.go`, `service.go`, `handler.go`, `routes.go` and their tests). Run them in order: US2, US3, US4.
- **Wiring (T027)**: after US4.
- **Polish**: T028–T030 in parallel after T027; T031 after them; T032 last.

### Task dependencies

| Task | Needs |
|---|---|
| T003 | T002 |
| T005 | T001, T004 |
| T007 | T001, T006 |
| T009 | T005, T007, T008 |
| T012 | T009, T010, T011 |
| T014, T016, T018 | their test tasks: T013, T015, T017 |
| T020, T022, T024 | their test tasks: T019, T021, T023 |
| T026 | T025 |
| T027 | T026 |
| T031 | T027–T030 |

### Parallel opportunities

- T001 ∥ T002 ∥ T004
- T011 alongside T010
- T028 ∥ T029 ∥ T030

## Implementation strategy

1. **MVP**: Foundational and US1. The app can show the watchlist.
2. **US2 (add)**: the core of the feature, including the concurrency guarantee.
3. **US3 (remove), US4 (`Symbols`), wiring.** After T027, `make run` serves all three routes.
4. **Contract check, docs, final gate, manual run.** Then feature 002's T022–T025 can finish `/v1/instruments`. Commits only with the owner's approval.
