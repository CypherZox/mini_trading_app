---
description: "Task list for feature 005: price history"
---

# Tasks: 005 Price history

**Input**: [`plan.md`](./plan.md), [`spec.md`](./spec.md), [`research.md`](./research.md), [`data-model.md`](./data-model.md), [`contracts/bars.openapi.yaml`](./contracts/bars.openapi.yaml), [`quickstart.md`](./quickstart.md), `backend-service/.specify/memory/constitution.md`.

**Tests**: Requested, test first. Constitution IV: tests cover the sdk, validation, the resolver, repositories, the service and the handler; no tests for plain types, DTOs, config or wiring. No test calls Alpaca.

**Order**: the phases follow the owner's build order (layer by layer). Story labels show which user story each task serves; US1 is complete at the end of Phase 9.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel with other [P] tasks whose dependencies are done (different files, no dependency between them)
- **[US1]** period chart (P1), **[US2]** scroll back (P2), **[US3]** charts during outages (P3), from spec.md

## Conventions

- Paths are relative to `backend-service/`. `bars/` means `services/trading/internal/bars/`; `alpaca/` means `sdk/alpaca/`.
- **Check gate**, from `backend-service/`, at the end of every implementation task. Fix the code until every step passes:
  1. `make generate`
  2. `gofmt -l .`, which must print nothing
  3. `make vet`
  4. `make build`
  5. `make test`
- **Test-first tasks** must fail for the expected reason before the matching implementation. Don't run the gate after them: Go won't compile a test that refers to missing code.
- **Fake time**: `testing/synctest` for cache lifetimes; fixed `time.Time` values passed as `now` for validation and the resolver. Production code calls `time.Now()`.
- **Calendar fixture**: resolver and calendar tests read `bars/testdata/calendar_v3.json` (T012), never a live call.
- **Mocks**: `alpaca/mocks/client.go` (existing directive); `bars/mocks/<file>_mock.go` via `//go:generate go tool mockgen -source=<file>.go -destination=mocks/<file>_mock.go -package=mocks`.
- **Test names** describe behaviour, with an `// FR-xxx`, `// SC-xxx` or `// R<n>` (research) comment.
- **Logging**: symbol, resolution, upstream status and counts only; never a URL, query string, header or key.
- **Never edit** spec.md, plan.md, research.md, data-model.md or the contract during implementation; if one looks wrong, stop and ask.
- **Same failure three times**: stop and report.
- **Explanations**: after each task, explain the change to the project owner on its own terms: why it was made, the idea behind it, and any effect on the React Native client (constitution workflow 5).
- **Spec alignment pending**: plan.md *Spec alignment* lists three places where the design differs from spec FR-016, FR-020 and FR-021 (future `to` refused, rounded window reported, `hasMore = len(points) > 0`). Tasks follow the plan.

---

## Phase 1: Setup

- [X] T001 Add `ALPACA_TRADING_URL` (plan *New configuration*): field `AlpacaTradingURL` in `services/trading/internal/config/config.go`, default `https://paper-api.alpaca.markets`; field `TradingURL` in `alpaca.Config` in `alpaca/client.go`, trailing `/` trimmed in `NewClient`; passed from config in the `alpaca.Client` provider in `services/trading/internal/app/app.go`. Recreate `.env.example` listing every variable `config.Load` reads, with blank values for secrets and defaults for the rest, never copied from `.env`. No test. Then run the check gate.
- [X] T002 [P] Move the symbol table test: create `services/trading/internal/symbol/symbol_test.go` with `TestNormalize`, the cases of `watchlist/service_test.go`'s `TestNormalizeSymbol` unchanged, calling `symbol.Normalize` and checking `symbol.ErrInvalid` (research R11); delete `TestNormalizeSymbol` from `watchlist/service_test.go`. Confirm the new test fails to compile (package missing).
- [X] T003 Create `services/trading/internal/symbol/symbol.go` with `Normalize(s string) (string, error)` and `ErrInvalid`, moving the pattern and dot-only rule from `watchlist/service.go`. In `watchlist/`, make `NormalizeSymbol` call `symbol.Normalize` (or replace its callers), and set `ErrInvalidSymbol = symbol.ErrInvalid` in `watchlist/model.go`. T002 passes and every other watchlist test passes unchanged. Then run the check gate and `make test-db`.

---

## Phase 2: Foundational — Alpaca client (blocks all stories)

- [X] T004 Tests first in `alpaca/client_test.go` for the shared request path (research R8): a 429 with `Retry-After: 7` gives `*APIError{Status: 429, RetryAfter: 7s}`; a 429 with only `X-RateLimit-Reset` gives the reset minus now, clamped to 1–60 s (inside a `synctest` bubble); neither header gives 0; existing `MostActives` tests keep passing against `DataURL`. Confirm the new tests fail.
- [X] T005 In `alpaca/client.go`, give `get` a base-URL parameter (`get(ctx, base, path, query, out)`), add `APIError.RetryAfter` filled per research R8, and update `alpaca/screener.go` to pass `c.cfg.DataURL`. T004 passes. Then run the check gate.
- [X] T006 [P] Tests first in `alpaca/assets_test.go` (research R1, R10): `Asset(ctx, "BTCUSD")` sends `GET {TradingURL}/v2/assets/BTCUSD` with both key headers and decodes `class` `crypto`, `exchange`, `status`; `BRK.B` is path-escaped correctly; 404 → `errors.Is(err, alpaca.ErrNotFound)`; 500 → `*APIError`. A test inside package `alpaca` checks the unexported data symbol is `BTC/USD`. Confirm they fail.
- [X] T007 Implement `alpaca/assets.go` and add `Asset` (exported `Class`, `Exchange`, `Status`; unexported data symbol), `ClassUSEquity`, `ClassCrypto` and `ErrNotFound` to `alpaca/models.go`; add `Asset` to the `Client` interface. T006 passes. Then run the check gate.
- [X] T008 [P] Tests first in `alpaca/marketdata_test.go` (research R2): `StockBars` sends `/v2/stocks/bars` with `symbols`, `timeframe`, `start`/`end` as RFC 3339, `feed=iex`, `adjustment=split`, `limit=10000`, `sort=asc`; `CryptoBars` sends `/v1beta3/crypto/us/bars` with `symbols=BTC/USD` (the asset's data symbol) and no `feed` or `adjustment`; both use `DataURL` and the key headers; two pages are joined by following `next_page_token` with `page_token`; at 10 pages the client stops and returns the bars read with `ErrPageLimit`; a missing symbol key → no bars, nil error; fractional `v` (`0.108155845`) and nanosecond `t` decode; 429 → `*APIError` with `RetryAfter`. Confirm they fail.
- [X] T009 Implement `alpaca/marketdata.go` (`StockBars`, `CryptoBars`, taking an `Asset`) and the `Bar` type and `ErrPageLimit` in `alpaca/models.go`; add both methods to `Client`. The sdk returns Alpaca's end-inclusive result unchanged. T008 passes. Then run the check gate.
- [X] T010 [P] Tests first in `alpaca/calendar_test.go` (research R4): `Calendar(ctx, start, end)` sends `GET {TradingURL}/v3/calendar/XNYS?start=YYYY-MM-DD&end=YYYY-MM-DD&timezone=UTC`; decodes `date`, `pre_start`, `core_start`, `core_end`, `post_end` with `Z` and with `-05:00` offsets; a day without `pre_start`/`post_end` decodes them as nil. Confirm they fail.
- [X] T011 Implement `alpaca/calendar.go` and `CalendarDay` in `alpaca/models.go`; add `Calendar` to `Client`. T010 passes. Then run the check gate (regenerates `alpaca/mocks/client.go`).
- [X] T012 Record `bars/testdata/calendar_v3.json`: one real `/v3/calendar/XNYS` response for 2026-11-01 to 2027-01-31 (covers Thanksgiving 2026-11-26, the 2026-11-27 early close, Christmas, New Year and the 2027-01-18 Monday holiday). Use a throwaway program in the scratchpad that calls `config.Load` and `alpaca.Client.Calendar` and writes only the response body; never print or save keys; delete the program afterwards. Check that 2026-11-27's `post_end` is 17:00 New York; if the shape differs from research R4, stop and report.
- [X] T013 [P] Write `bars/model.go` per data-model.md: `Resolution` (values, `Duration`), `Period` (with its resolution), `Kind`, `Query`, `Window` (with `Bars(res)`), `Session`, `Bar`, `Result`, `MaxBars = 2000`, and the errors in data-model.md *Errors* (`ErrInvalidQuery`, `ErrInvalidPeriod`, `ErrInvalidResolution`, `ErrInvalidWindow`, `ErrWindowTooLarge`, `*BusyError{RetryAfter}`, `ErrUnavailable`). No test (plain types). Then run the check gate.

**Checkpoint**: the sdk can fetch assets, bars and the calendar; the domain types exist.

---

## Phase 3: Query validation

- [X] T014 [US1] Table tests first in `bars/query_test.go` for `ParseQuery(symbol string, q url.Values, now time.Time) (Query, error)` with a fixed `now` (research R6): valid period; valid window; symbol `a b` → `symbol.ErrInvalid`; period and window together, and neither → `ErrInvalidQuery`; `period=2D` → `ErrInvalidPeriod`; `resolution=2Min` → `ErrInvalidResolution`; window missing `from`, `to` or `resolution`, non-integer `from`, `from == to`, `from > to`, `to = now + 61s` → `ErrInvalidWindow`; `to = now + 60s` accepted; symbol upper-cased. Confirm they fail.
- [X] T015 [US1] Implement `ParseQuery` in `bars/query.go`, checking in the order of plan *Window resolution* step 1. T014 passes. Then run the check gate.

---

## Phase 4: Window resolver

- [X] T016 [US1] Table tests first in `bars/window_test.go` for `Resolve` + `Round` + the cap, period cases, with sessions from `testdata/calendar_v3.json` and fixed `now` (research R3, R5; FR-010 to FR-014; SC-003): stock 1D on a weekday at 05:00 (pre-market), 11:00 (core), 18:00 (after hours) New York → today's session, `to` = now rounded up to 5 min; at 02:00 Tuesday → Monday's full session; on Saturday → Friday's; on Tuesday 2027-01-19 at 02:00 → Friday 2027-01-15 (Monday holiday); on 2026-11-27 at 19:00 → that session, ending 17:00; on 2026-11-26 (Thanksgiving) → 2026-11-25. Stock 1W across a weekend and across Thanksgiving → exactly five sessions. 1M, 3M, 1Y, 5Y → trailing `AddDate` windows. Crypto 1D and 1W → `[now − 24h, now)` and `[now − 7d, now)`, rounded. Unknown → crypto rules. Rounding: intraday on Unix multiples; stock `1Day`/`1Week` at New York midnight and Monday, including the 2026-11-01 DST change; crypto at UTC midnight and Monday. Every period's window holds ≤ `MaxBars`. Confirm they fail.
- [X] T017 [US2] Add explicit-window cases to `bars/window_test.go` (FR-015, FR-017; US2 scenarios 2–3, 5): a weekday stock window overlapping a session is unchanged except rounding; a stock window Saturday 12:00Z → Sunday 12:00Z moves to end at Friday's `post_end` with the same 24 h length; one inside Thanksgiving moves to 2026-11-25; a crypto window on a weekend is never moved; after rounding, exactly 2,000 bars is accepted and 2,001 is refused with `ErrWindowTooLarge`. Confirm they fail.
- [X] T018 Implement `Resolve(q Query, kind Kind, sessions []Session, now time.Time) (Window, error)`, `Round` and the cap check in `bars/window.go` (plan *Window resolution* steps 2–4). T016 and T017 pass. Then run the check gate.

---

## Phase 5: Calendar repository

- [X] T019 [P] [US1] Tests first in `bars/calendar_test.go` with a mocked `alpaca.Client` (research R4): `Sessions(ctx, from, to)` calls `Calendar` once per touched month (`YYYY-MM`) and maps `pre_start`/`post_end` to `Session.Start`/`End`, falling back to core times when nil; a past month is reused for 24 h and the current month for 1 h, then refetched (`synctest`); at most 36 months are kept, oldest out. Confirm they fail.
- [X] T020 [US3] Add to `bars/calendar_test.go`: when `Calendar` fails, an expired month is still served; with nothing kept, the error is `ErrUnavailable` (or `*BusyError` for a 429). Confirm they fail.
- [X] T021 Implement `bars/calendar.go` (`Calendar` interface, private struct, `NewCalendar(client alpaca.Client, log *zap.Logger) Calendar`, mockgen directive). T019 and T020 pass. Then run the check gate.

---

## Phase 6: Bars repository

- [X] T022 [P] [US1] Tests first in `bars/repository_test.go` with a mocked `alpaca.Client` (research R7, R10; FR-022 to FR-024, FR-032): `Kind` maps `us_equity` → `Stock`, `crypto` → `Crypto`, `us_option` → `Unknown`, `ErrNotFound` → `Unknown`; assets are kept 24 h and not-found 1 h (`synctest`); `Bars` calls `StockBars` for stocks and `CryptoBars` for crypto with the kept asset; bars with `t < from` or `t >= to` are dropped; fields map to `Bar`; a second identical call within 1 h makes no upstream call and one after 1 h does; a window whose `to` advanced by one bar is a new key; ten concurrent misses for one key make one upstream call (all get the same bars); `ErrPageLimit` keeps the bars read and logs a warning; `Unknown` returns no bars without a call; more than 500 entries evicts the oldest. Confirm they fail.
- [X] T023 [US3] Add to `bars/repository_test.go` (FR-033; US3 scenarios 1–2; research R8): upstream error with a kept copy (fresh or expired) → the copy, logged at warn with status only; 429 with nothing kept → `*BusyError` carrying `RetryAfter`; 5xx, network error and 401 with nothing kept → `ErrUnavailable` (401 logged at error); a failed asset lookup with a kept asset serves it. Confirm they fail.
- [X] T024 Implement `bars/repository.go` (`Repository` interface with `Kind` and `Bars`, private struct, `NewRepository(client alpaca.Client, log *zap.Logger) Repository`, mockgen directive, in-flight map of done channels, insertion-order eviction, debug log `upstream bars fetched` with symbol, resolution and count). T022 and T023 pass. Then run the check gate.

---

## Phase 7: Service

- [X] T025 [US1] Tests first in `bars/service_test.go` with mocked `Repository` and `Calendar` (plan *Service*): a stock period request calls `Kind`, then `Sessions`, then `Bars` with the resolved, rounded window and returns `HasMore: true` with bars; crypto skips `Sessions`; `Unknown` skips `Sessions` and `Bars` and returns an empty result with `HasMore: false`; an invalid query returns its error with no repository call; `ErrWindowTooLarge` returns before `Bars`; repository and calendar errors pass through; an explicit window echoes `Period` empty and the moved window ([US2]). Use `synctest` so `now` is fixed. Confirm they fail.
- [X] T026 Implement `bars/service.go` (`Service` interface with `Bars(ctx, symbol string, q url.Values) (Result, error)`, private struct, `NewService(repo Repository, cal Calendar) Service`, mockgen directive). T025 passes. Then run the check gate.

---

## Phase 8: HTTP

- [X] T027 [P] [US1] Handler tests first in `bars/handler_test.go`, serving `NewRoutes` through a `ServeMux` with a stub verifier and a mocked `Service` (contract): `?period=1D` → 200 matching golden `testdata/bars_period.json` (`period` `"1D"`, Unix seconds, field names per contract); the symbol reaches the service as sent and the body's `symbol` is upper-cased; an empty result → `"points":[]` and `"hasMore":false`; each 400 error from data-model.md *Errors* → its code and the contract's message; no token → 401; an unexpected error → 500 `internal` with no detail; `Cache-Control: no-store` on 200, 400, 401 and 500. Confirm they fail.
- [X] T028 [US2] Add to `bars/handler_test.go`: `?resolution=1Hour&from=…&to=…` passes the query through and the body has `"period":null` and the window from the result. Confirm it fails.
- [X] T029 [US3] Add to `bars/handler_test.go` (research R8): `*BusyError{RetryAfter: 12s}` → 503 `market_data_busy` with `Retry-After: 12`, and with zero → `Retry-After: 10`; `ErrUnavailable` → 503 `market_data_unavailable` with `Retry-After: 5`; both with `no-store`. Confirm they fail.
- [X] T030 Implement `bars/dto.go` (response with `period *string`, `points` never nil), `bars/handler.go` (`Handler` with `Bars`, `NewHandler(svc Service, log *zap.Logger) Handler`, error mapping, `Retry-After`) and `bars/routes.go` (`NewRoutes(h Handler, v middleware.Verifier) []httpx.Route`, `GET /v1/instruments/{symbol}/bars` → `middleware.Chain(http.HandlerFunc(h.Bars), middleware.NoStore, middleware.RequireAuth(v))`). T027–T029 pass. Then run the check gate.

---

## Phase 9: Wiring

- [X] T031 Write `bars/module.go` (`fx.Module("bars", …)` providing `NewCalendar`, `NewRepository`, `NewService`, `NewHandler` and `NewRoutes` into `group:"routes,flatten"`); add `bars.Module` after `instruments.Module` in `app/app.go`; add `import _ "time/tzdata"` to `services/trading/cmd/server/main.go`. No test (wiring). Run the check gate, then confirm `make run` starts with no fx errors on a free port and that `AAPL?period=1D` and `BTCUSD?period=1D` return 200. Stop the server afterwards.

**Checkpoint**: US1, US2 and US3 work end to end.

---

## Phase 10: Polish

- [X] T032 [P] Check `contracts/bars.openapi.yaml` against the handler: every status, error code, message, header (`Retry-After`, `Cache-Control`) and field name, and that `testdata/bars_period.json` validates against the `Bars` schema. If they differ, stop and ask; don't edit the contract.
- [X] T033 [P] Update `../specs/00-architecture.md` (plan *Order of work* step 8; constitution workflow 3): §6 — `GET /v1/instruments/{symbol}/bars` row Built with a link to this contract and its error codes; "Chart periods" Decided, with the session-based 1D/1W, trailing 1M–5Y, rounding, 2,000-bar cap and 1 h caching; "Symbols" — crypto requests use Alpaca's no-separator form (`BTCUSD`) and the class comes from the assets endpoint, replacing the `BTC-USD` proposal. §6.1 — assets and the v3 calendar (`/v3/calendar/XNYS`) are on the trading host (`ALPACA_TRADING_URL`); crypto bars need keys; bars `end` is inclusive; 429 carries `X-RateLimit-Reset`. §12 — `ALPACA_TRADING_URL` Built.
- [X] T034 Final gate: `make generate`, `gofmt -l .` (prints nothing), `make vet`, `make build`, `make test`, `make test-db`. Confirm Alpaca types are imported only in `sdk/alpaca`, `bars/repository.go`, `bars/calendar.go`, `instruments/repository.go`, `app.go` and tests (`grep -rn 'sdk/alpaca' services/`); no package-level mutable state; no URL, query string or key in logs; mocks only generated.
- [X] T035 Run the manual scenarios in `quickstart.md` §3 against a running server on a free port and report the results. Stop the server afterwards.

---

## Dependencies

```text
T001 ─┐
T002 → T003 ─┐
              ├─ T004 → T005 → {T006→T007, T008→T009, T010→T011} → T012
              │                                                    T013 (after T005)
T013 → T014 → T015 → T016 → T017 → T018
T013 → T019 → T020 → T021            (needs T011, T012)
T013 → T022 → T023 → T024            (needs T007, T009)
T018, T021, T024 → T025 → T026 → T027/T028/T029 → T030 → T031 → T032, T033 → T034 → T035
```

- US1 needs Phases 1–9 except the [US2] and [US3] test tasks; US2 and US3 add test cases to the same files and share each phase's single implementation task.
- Phase 3–4 (pure functions) and Phases 5–6 (repositories) are independent once Phase 2 is done.

## Parallel examples

- After T005: T006, T008 and T010 (three sdk test files), then T007, T009 and T011.
- After T013: T014 (`query_test.go`), T019 (`calendar_test.go`) and T022 (`repository_test.go`).
- T028 and T029 follow T027 in the same file, so they run one after another.
- T032 and T033.

## Implementation strategy

1. **MVP (US1)**: Phases 1–9 with only the [US1] test cases; `period` charts for stocks and crypto.
2. **US2**: T017 and T028 cases; scroll-back windows move and tile.
3. **US3**: T020, T023 and T029 cases; outages serve kept copies or 503 with `Retry-After`.
4. **Polish**: contract check, architecture doc, final gate, quickstart.

In this build order the US2 and US3 cases sit next to the US1 cases in each phase, so all three stories finish at T031.
