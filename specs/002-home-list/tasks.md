---
description: "Task list for feature 002: home list (watchlist + most active)"
---

# Tasks: 002 Home list (watchlist + most active)

> **Dependency status (2026-12-18).** The watchlist dependency is ready: feature 004 built `watchlist.Service`, whose `Symbols(ctx, userID) ([]string, error)` satisfies `instruments.WatchlistReader` (checked by compiling an assignment). Feature 003's `RequireAuth` and `middleware.Verifier` are also available. T023–T025 are no longer blocked on the watchlist or on auth; bind it in `app.go` with `func(s watchlist.Service) instruments.WatchlistReader { return s }`. Note: this feature's `spec.md` FR-020 says the 24-symbol rule moved to feature 003; it now lives in feature 004 (`specs/004-watchlist`).

**Input**: [`plan.md`](./plan.md), [`spec.md`](./spec.md), [`research.md`](./research.md), [`data-model.md`](./data-model.md), [`dtos.md`](./dtos.md), [`contracts/instruments.openapi.yaml`](./contracts/instruments.openapi.yaml), and `backend-service/.specify/memory/constitution.md`

**Tests**: Requested. Constitution IV requires them for complex logic and handlers, so each one is written before the code it tests and must fail first. Wiring, config and plain types get no tests.

**Scope of this run**: everything that doesn't need feature 003. The tasks that do need it are in Phase 5 and marked **BLOCKED**.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel with other [P] tasks in the same phase (different files, no dependency between them)
- **[US1]**, **[US2]**: user stories from spec.md
- **BLOCKED (003)**: don't start until feature 003 is merged

## Conventions

- Paths are relative to `backend-service/`. `instruments/` means `services/trading/internal/instruments/`.
- **Check gate**: every implementation task ends with this, run from `backend-service/`. Fix the code until every step passes:
  1. `make generate`
  2. `gofmt -l .`, which must print nothing
  3. `make vet`
  4. `make build`
  5. `make test`
- **Test-first tasks** must fail for the expected reason, such as an undefined function or a wrong result. Don't run the check gate after them: Go won't compile a test that refers to code that doesn't exist yet.
- **Mocks**: use `//go:generate go tool mockgen -source=<file>.go -destination=mocks/<file>.go -package=mocks`, as `go.mod` declares `mockgen` as a tool. Never edit generated mocks.
- **Explanations**: after each task, explain the change to the project owner on its own terms: why it was made, the idea behind it, and any effect on the React Native client (constitution workflow 5).

---

## Phase 1: Setup

**Purpose**: Alpaca configuration. No tests (wiring).

- [X] T001 [P] Add `AlpacaAPIKey` (`ALPACA_API_KEY`, required), `AlpacaSecretKey` (`ALPACA_SECRET_KEY`, required) and `AlpacaDataURL` (`ALPACA_DATA_URL`, default `https://data.alpaca.markets`) to `Config` in `services/trading/internal/config/config.go`. Report missing required keys through the existing `errors.Join`, naming the variable but never its value (plan §6.1). Then run the check gate.
- [X] T002 [P] Add `ALPACA_API_KEY=`, `ALPACA_SECRET_KEY=` and `ALPACA_DATA_URL=https://data.alpaca.markets` to `.env.example`, with a one-line comment that the keys stay on the backend. Then run the check gate.

---

## Phase 2: Foundational

**Purpose**: the Alpaca client and the domain types that both user stories use.

**⚠️ No user story work can start until this phase is complete.**

### Tests

- [X] T003 Write `sdk/alpaca/client_test.go` (package `alpaca`) against an `httptest.Server`. Cover: both `APCA-API-KEY-ID` and `APCA-API-SECRET-KEY` are sent; the path is `/v1beta1/screener/stocks/most-actives` with `by=volume&top=24`; a `last_updated` with nanoseconds (`2026-12-17T00:59:00.059996474Z`) decodes; 401, 429 and 500 each return a `*APIError` with the right `Status` (check with `errors.As`); a context cancelled before the call returns an error. These tests must fail until T004–T006 are done.

### Implementation

- [X] T004 [P] Define `MostActivesResponse` and `MostActive` in `sdk/alpaca/models.go`, exactly as in dtos.md §1. Then run the check gate.
- [X] T005 [P] In `sdk/alpaca/client.go`, define `Config{DataURL, APIKey, SecretKey string; Timeout time.Duration}` (timeout defaults to 5 seconds), the `Client` interface with `MostActives(ctx, by string, top int) (MostActivesResponse, error)`, a private `client` struct with `NewClient(Config) Client`, an unexported `get(ctx, path string, query url.Values, out any) error` helper that sets both key headers, and `APIError{Status int; Code string}` with an `Error()` method. Non-2xx responses become `*APIError`; transport errors are wrapped with `%w`. Never log or include headers, keys or response bodies in errors (plan §6.2). Add a `//go:generate` mockgen directive for `Client`, with output in `sdk/alpaca/mocks/`. Then run the check gate.
- [X] T006 Implement `MostActives` in `sdk/alpaca/screener.go` using `get`. It depends on T004 and T005. T003 must now pass. Then run the check gate.
- [X] T007 [P] Define the domain types `Section` (the constants `SectionWatchlist` and `SectionMostActive`), `MostActive`, `RankEntry`, `Ranking`, `Item` and `List` in `instruments/model.go`, as in plan §6.3. These are the types for data-model.md entities `Ranking.Entries`, `RankEntry.Rank`, `Item.Section`, `Item.MostActive` (a pointer, so it can be nil), `List.MostActiveAsOf` (a pointer, so it can be nil) and `List.Warnings`. Add the constant `WarningMostActiveUnavailable = "most_active_unavailable"`. No test. Then run the check gate.

**Checkpoint**: the client calls the screener and its tests pass; the domain types compile.

---

## Phase 3: User Story 1 - Watchlist first, most active fills the rest (P1) 🎯 MVP

**Goal**: the service and handler build the 24-item home list from the watchlist and a cached ranking.

**Independent test**: `make test` passes the merge, repository-cache, service and handler tests. No server, database or Alpaca is needed.

### Tests for User Story 1

- [X] T008 [P] [US1] Write table tests for `merge(symbols []string, ranking Ranking, size int) List` in `instruments/merge_test.go` (package `instruments`). Cover:
  - `w` = 0, 5 and 24
  - full overlap and partial overlap between watchlist and ranking
  - a ranking shorter than `24 − w`
  - order: watchlist in the given order (newest first, per data-model.md *Watchlist symbols*), then ranking entries by rank
  - rank, volume and trade count attached to a watchlist symbol that is in the ranking, and `nil` otherwise (data-model.md `Item.MostActive`)
  - `MostActiveAsOf` equals `ranking.AsOf`
  - every case: at most 24 items and no duplicate symbols (data-model.md `List.Items`, SC-001)

  Covers FR-002 and FR-010 to FR-015. These tests must fail until T010.
- [X] T009 [P] [US1] Write cache tests in `instruments/repository_test.go` (package `instruments`). Use an `httptest` fake Alpaca behind a real `alpaca.NewClient`, a fake clock passed as `now func() time.Time`, and an atomic counter of upstream calls. Cover:
  - two calls within 60 seconds make one upstream call
  - a call after 60 seconds refetches
  - 10 goroutines missing the cache at once make exactly one upstream call
  - `RankEntry.Rank` is the 1-based position (data-model.md `RankEntry`)
  - `Ranking.AsOf` is Alpaca's `last_updated`

  Covers FR-030 and SC-002. These tests must fail until T011.

### Implementation for User Story 1

- [X] T010 [US1] Implement the pure function `merge` in `instruments/service.go`, following plan §6.5 and data-model.md *Merge rule*: index the ranking by symbol, put watchlist items first, then add ranking entries that aren't in the watchlist until `size`. T008 must pass. Then run the check gate.
- [X] T011 [US1] Implement `RankingRepository` in `instruments/repository.go`: an interface with `MostActive(ctx) (Ranking, error)`, a private struct holding an `alpaca.Client`, a `now func() time.Time`, a `sync.Mutex`, the cached `Ranking` and when it was fetched; and a `NewRankingRepository(client alpaca.Client) RankingRepository` that uses `time.Now`, plus an unexported constructor that takes a clock, for tests. Hold the mutex while checking and refreshing, so concurrent misses share one call (research R1). Call `MostActives(ctx, "volume", 24)` and map Alpaca types to `Ranking` here. Alpaca types must not leave this file (constitution III). Add a `//go:generate` mockgen directive. T009 must pass. Then run the check gate.
- [X] T012 [US1] Write service tests in `instruments/service_test.go` (package `instruments_test`), using generated mocks of `WatchlistReader` and `RankingRepository`. Cover: with 24 symbols, `RankingRepository.MostActive` is never called and `MostActiveAsOf` is nil; with 5 symbols, the result is the merged list. Covers FR-011 and SC-002. These tests must fail until T013.
- [X] T013 [US1] In `instruments/service.go`, add the `WatchlistReader` interface (`Symbols(ctx, userID string) ([]string, error)`, plan §4), the constant `HomeListSize = 24`, the `Service` interface with `HomeList(ctx, userID) (List, error)`, a private struct and `NewService(WatchlistReader, RankingRepository) Service`. Follow plan §6.5 steps 1, 2 and 4; step 3's error path is T018. Add a `//go:generate` mockgen directive covering `Service` and `WatchlistReader`. T012 must pass. Then run the check gate.
- [X] T014 [US1] Add fixtures to `instruments/testdata/`: `list_mixed.json` (a watchlist item with a rank, a watchlist item with `"mostActive": null`, a most-active item, `warnings: []`) and `list_watchlist_full.json` (`"mostActiveAsOf": null`). Both must match `contracts/instruments.openapi.yaml`, following research R2. Then write handler tests in `instruments/handler_test.go` (package `instruments_test`), using the generated `Service` mock and a stub user-ID function. Cover: status 200, `Content-Type: application/json`, and a body equal to each fixture, compared as decoded JSON rather than as strings. These tests must fail until T015 and T016.
- [X] T015 [P] [US1] Implement the response types and `toResponse(List) ListResponse` in `instruments/dto.go`, as in dtos.md §2. `MostActiveAsOf` becomes milliseconds or nil; `Warnings` is always an empty array when there are none, never `null` (data-model.md `List.Warnings`). Then run the check gate.
- [X] T016 [US1] Implement `Handler` with `List(w, r)` in `instruments/handler.go`. Use `NewHandler(svc Service, userID func(context.Context) (string, bool)) Handler`, so the handler doesn't need feature 003 to compile; T023 binds this function to `middleware.UserID`. If there's no user ID, send 500 `internal`, because that means the wiring is wrong. Otherwise call `HomeList`, then `httpx.WriteJSON(w, 200, toResponse(list))`. T014 must pass. Then run the check gate.

**Checkpoint**: User Story 1's logic works in tests, end to end from the handler to the fake Alpaca.

---

## Phase 4: User Story 2 - The list still works when the screener fails (P2)

**Goal**: errors from the screener degrade the list, and errors reading the watchlist are reported (FR-040, FR-041, FR-043).

**Independent test**: `make test` passes the failure-path tests below as well as all of User Story 1's tests.

### Tests for User Story 2

- [X] T017 [P] [US2] Add to `instruments/repository_test.go`: when a fetch fails after the 60 seconds are up and a cached value exists, that cached value is returned with no error, however old it is; when a fetch fails with nothing cached, the error is returned. Use the fake Alpaca returning 500, and the fake clock. Covers FR-040 and the data-model.md *Cache state* diagram. These tests must fail until T020.
- [X] T018 [P] [US2] Add to `instruments/service_test.go`: when the repository returns an error, the result is the watchlist items plus `most_active_unavailable`, with no error and `MostActiveAsOf` nil; when the watchlist read fails, the error is returned and the repository isn't called. Covers FR-040 and FR-041. These tests must fail until T021.
- [X] T019 [P] [US2] Add the fixture `instruments/testdata/list_unavailable.json` (watchlist items only, `"warnings": ["most_active_unavailable"]`, `"mostActiveAsOf": null`) and handler tests in `instruments/handler_test.go`: one where the body matches that fixture; one where a service error gives 500 with the shared error shape and contains no Alpaca field names or error text (FR-041, FR-043); and one where a missing user ID gives 500. These tests must fail until T022.

### Implementation for User Story 2

- [X] T020 [US2] In `instruments/repository.go`, on a failed fetch, return the cached ranking if there is one and log a `zap` warning with only the status, or the error type for transport errors. Otherwise return the error. Inject `*zap.Logger` through the constructors. T017 must pass. Then run the check gate.
- [X] T021 [US2] In `instruments/service.go`, implement plan §6.5 step 3: if the repository fails, return the watchlist items with `WarningMostActiveUnavailable`. Wrap watchlist read errors and return them. T018 must pass. Then run the check gate.
- [X] T022 [US2] In `instruments/handler.go`, map service errors to `httpx.WriteError(w, 500, "internal", "Couldn't load the list. Try again.")`, and log the error with `zap` without request headers. T019 must pass. Then run the check gate.

**Checkpoint**: both stories are complete in tests. The feature is ready to wire up once 003 lands.

---

## Phase 5: Wiring (BLOCKED by 003)

**Purpose**: expose the endpoint. This needs `middleware.RequireAuth`, `middleware.UserID` and `watchlist.Service.Symbols` from feature 003 (plan §4). No tests (wiring), but the handler tests already cover behaviour.

- [X] T023 [US1] **BLOCKED (003)** Write `NewRoutes(h Handler, auth <003's RequireAuth type>) []httpx.Route` in `instruments/routes.go`, returning `GET /v1/instruments` → `middleware.Chain(http.HandlerFunc(h.List), auth)`. Provide `middleware.UserID` to `NewHandler` (T016). Then run the check gate.
- [X] T024 [US1] **BLOCKED (003)** Write `Module = fx.Module("instruments", …)` in `instruments/module.go`, providing `NewRankingRepository`, `NewService`, `NewHandler` and `NewRoutes` with `fx.ResultTags(`group:"routes,flatten"`)`, following `auth/module.go`. Depends on T023. Then run the check gate.
- [X] T025 [US1] **BLOCKED (003)** In `services/trading/internal/app/app.go`, provide `alpaca.Client` from `config.Config` (`alpaca.NewClient(alpaca.Config{…})`), bind `watchlist.Service` to `instruments.WatchlistReader` with a plain `fx.Provide(func(s watchlist.Service) instruments.WatchlistReader { return s })`, and add `instruments.Module`. Depends on T024. Then run the check gate, and check that the server starts with keys and stops with a clear message without them (quickstart §2).

---

## Phase 6: Polish and cross-cutting

- [X] T026 [P] Update `../specs/00-architecture.md`. In §6, change the `GET /v1/instruments` row's source to "Postgres watchlist + Alpaca screener" and link to `specs/002-home-list/contracts/instruments.openapi.yaml`. In §6.1, add the screener endpoint `GET /v1beta1/screener/stocks/most-actives`. In §12, move the Alpaca key and secret from **Next** to **Built**. This is constitution workflow 3. No check gate: docs only.
- [X] T027 Review against the constitution: confirm the Alpaca packages are imported only in `sdk/alpaca`, `instruments/repository.go`, `app.go` and tests (`grep -rn 'sdk/alpaca' services/`); no package-level mutable state; no secrets in logs; mocks only generated. Then run the check gate one last time.
- [X] T028 **BLOCKED (003)** Run the manual scenarios in `quickstart.md` §3 against a running server and note the results in the pull request description.

---

## Dependencies and execution order

### Phases

- **Setup (T001–T002)**: no dependencies.
- **Foundational (T003–T007)**: T003 first (tests), then T004, T005 and T007 in parallel, then T006. Blocks both stories.
- **US1 (T008–T016)**: needs Foundational.
- **US2 (T017–T022)**: needs US1's files to exist (it extends the same repository, service and handler).
- **Wiring (T023–T025)**: BLOCKED until 003 is merged, then needs US1 and US2.
- **Polish**: T026 can run any time; T027 after US2; T028 after Wiring.

### Within each story

The test task comes first and must fail. Then the implementation makes it pass, followed by the check gate. Order: repository → service → DTO → handler.

### Task dependencies

| Task | Needs |
|---|---|
| T006 | T003, T004, T005 |
| T010 | T007, T008 |
| T011 | T006, T007, T009 |
| T012 | T010, T011 (mocks generated) |
| T013 | T012 |
| T014 | T013 (`Service` mock) |
| T016 | T014, T015 |
| T020 | T017 |
| T021 | T018 |
| T022 | T019 |
| T023 → T024 → T025 | 003, T022 |

### Parallel opportunities

- T001 ∥ T002
- T004 ∥ T005 ∥ T007 (after T003)
- T008 ∥ T009 (different test files)
- T015 alongside T014
- T017 ∥ T018 ∥ T019 (different test files)
- T026 at any time

## Parallel example: User Story 1

```text
Together:  T008 merge_test.go   |  T009 repository_test.go
Then:      T010 merge           |  T011 RankingRepository
Then:      T012 → T013 service
Together:  T014 handler tests + fixtures  |  T015 dto.go
Then:      T016 handler
```

## Implementation strategy

1. **MVP**: Phases 1–3. All of User Story 1's logic is tested, with no dependence on 003.
2. **Then**: Phase 4, for the failure paths.
3. **When 003 lands**: Phase 5, then T028 runs the endpoint end to end.
4. T026 and T027 before the pull request. Commits only with the project owner's approval (constitution workflow 6).

## Phase 7: Convergence

- [X] T029 [US1] Make `GET /v1/instruments` responses uncacheable: test first in a new `instruments/routes_test.go` that serves `NewRoutes(h, stubVerifier)` through an `http.ServeMux` and asserts `Cache-Control: no-store` on both the 200 and the 401 (no token) responses; confirm it fails, then change `instruments/routes.go` to `middleware.Chain(http.HandlerFunc(h.List), middleware.NoStore, middleware.RequireAuth(v))`, as in `watchlist/routes.go`. Then run the check gate. per plan: per-user responses follow the watchlist route pattern (partial)
- [X] T030 [P] In `../specs/00-architecture.md` §6, set the `GET /v1/instruments` row's status to "Built" (drop "route wiring waits for 003"). per T026, constitution workflow: contract change updates the architecture spec (missing)
- [X] T031 [P] In `quickstart.md` §3, read the guest token with `jq -r .accessToken` and drop the sentence calling `.token` a guess, so the manual scenarios send a real token. per T028 (partial)
- [X] T032 Run the check gate and `make test-db` one last time after T029–T031. per T027 (partial)
