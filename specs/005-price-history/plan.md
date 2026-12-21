# Implementation plan: 005 Price history

**Branch**: `005-price-history` | **Date**: 2026-12-19 | **Spec**: [`spec.md`](./spec.md)

**Inputs**: [`spec.md`](./spec.md) (with its 2026-12-19 clarification), `backend-service/.specify/memory/constitution.md`, [`../00-architecture.md`](../00-architecture.md) §6 and §6.1, [`../go-conventions.md`](../go-conventions.md), and the patterns of features 002–004 (`sdk/alpaca` client, `instruments` cache, `watchlist` routes).

## Backward pagination amendment · API 0.3.0

Period loads check for earlier bars with the same cached read used by the next scroll.
A resolution and an exclusive before timestamp select the latest 201 available bars, even
across empty windows. The SDK uses descending order, an explicit Unix epoch start, and
an inclusive provider end one second before the cursor. It follows partial provider pages.
The repository returns ascending candles. The service keeps the newest 200 and uses the
extra candle to set hasMore. A nonempty cursor page starts at its first candle and ends
at the supplied before. A terminal empty page starts at zero. Fixed windows keep their
existing behaviour for reconstruction. Deploy the API before the frontend.

## Summary

`GET /v1/instruments/{symbol}/bars` returns one instrument's bars for the detail-screen chart, by period or by explicit window. It lives in the existing stub package `services/trading/internal/bars`, layered handler → service → repositories, behind `middleware.NoStore` and `middleware.RequireAuth`. The service resolves the window with pure functions (sessions from the exchange calendar for stocks, trailing for crypto), rounds it to the bar grid, checks the 2,000-bar cap, and asks the repository for bars. The repository finds the asset class, fetches bars from Alpaca through `sdk/alpaca`, and keeps results per (symbol, resolution, window) for up to an hour, serving kept copies when Alpaca fails. Symbol validation moves out of the watchlist into a shared `internal/symbol` package.

## Technical context

| Item | Value |
|---|---|
| Language | Go 1.27.5, module `github.com/CypherZox/sarwa_mini_trading/backend-service` |
| HTTP | `net/http` `ServeMux`; `r.PathValue("symbol")`; query parsed with `strconv` |
| Upstream | Alpaca market data host (bars) and trading host (assets, v3 calendar), via `sdk/alpaca` only |
| Storage | None. In-memory caches built from the standard library (`sync`, a map plus an insertion-order queue) |
| Time | `time.Now()` in production; `testing/synctest` and injected `now` in tests; `America/New_York` from embedded `time/tzdata` |
| Auth | `middleware.RequireAuth(middleware.Verifier)` (feature 003); no user data read |
| DI | Uber Fx; routes join `group:"routes,flatten"` |
| Tests | Unit tests only (`make test`); sdk against `httptest.Server`; mocks via `go tool mockgen` |
| Performance | SC-001: cached ≤ 0.5 s, uncached ≤ 2 s at p95. One upstream bars call per uncached request (≤ 2,000 bars), plus at most one asset and one calendar call when those caches are cold |
| Rate budget | Research R9: ≤ 1 market data call per distinct chart per hour |

### New dependencies (constitution VIII)

None. In-flight sharing is a small map of channels instead of `golang.org/x/sync/singleflight`; `time/tzdata` is standard library.

### New configuration

`ALPACA_TRADING_URL` (default `https://paper-api.alpaca.markets`). Not a secret. Added to `config.Config`, to `alpaca.Config.TradingURL`, and to `.env.example`. Note: `backend-service/.env.example` is currently missing from the working tree (feature 003 created it); the task recreates it with every variable, values blank or defaults, never copied from `.env`.

## Constitution check

| Principle | Result |
|---|---|
| I. Layered design | Handler decodes query and maps errors; service validates, resolves and rounds (pure functions); repositories fetch, cache and map. The calendar is a repository too. |
| II. Interfaces and DI | `Handler`, `Service`, `Repository`, `Calendar` interfaces with private structs and `NewX`; one `bars.Module`; caches are struct fields, no package-level mutable state; mocks generated. |
| III. Explicit boundaries | Alpaca URLs, `BTC/USD`, `us_equity`, `next_page_token`, `X-RateLimit-Reset` stay in `sdk/alpaca` (and the class mapping in `bars/repository.go`, which the constitution allows). `pkg/` is not changed. The domain sees `Kind`, `Bar`, `Session`. |
| IV. Focused testing | Tests for the sdk, the resolver and validation (table, fake time), repositories (cache, sharing, stale, 429) and the handler. No tests for `module.go`, `routes.go` wiring, or getters. No live Alpaca. |
| V. Security | Route behind `RequireAuth`; keys only in sdk headers; no user data. |
| VI. Traceability | Shared error shape; `NoStore` and `RequireAuth` composed with `middleware.Chain`; logs carry symbol, resolution, status and counts, never URLs, query strings, headers or keys. |
| VII. Resilient live data | Not applicable (no streaming). |
| VIII. Simplicity | No new dependencies; caches are plain maps with an insertion-order queue. |
| Workflow 3 | Contract change: tasks update `00-architecture.md` §6 and §6.1 in the same change. |

No exceptions.

## Spec alignment (owner decision needed)

The design input changes three spec requirements. The plan follows the design input; the spec should be amended to match before `/speckit-tasks` (or the plan changed back):

| Spec | Says | Plan does | Why |
|---|---|---|---|
| FR-016, edge case "`to` in the future" | cut a future `to` to now | explicit `to > now + 60s` → 400 `invalid_window`; period windows end at `now` rounded **up**, so the reported `to` can be up to one bar in the future | Rounding to the bar grid keeps cache keys stable within a bar and makes windows tile |
| FR-020 | report the window "after any moving or cutting" | reports it after moving and **rounding** | same |
| FR-021 | Earlier bars exist | Period and cursor pages use a cached descending lookup, 200 candles plus one extra | Sparse windows cannot prove exhaustion. Fixed windows keep the nonempty indicator for compatibility. |

## Project structure

### Documentation (`specs/005-price-history/`)

```text
spec.md  plan.md  research.md  data-model.md  quickstart.md
contracts/bars.openapi.yaml
checklists/requirements.md
tasks.md            (next: /speckit-tasks)
```

### Source (`backend-service/`)

```text
sdk/alpaca/
├── client.go           EDIT  Config.TradingURL; get(ctx, base, path, query, out); APIError.RetryAfter
│                             (Retry-After, else X-RateLimit-Reset − now, clamped 1–60 s); Client gains
│                             Asset, StockBars, CryptoBars, Calendar
├── assets.go           NEW (stub)  GET {Trading}/v2/assets/{symbol}; 404 → ErrNotFound; opaque Asset
├── marketdata.go       NEW (stub)  StockBars / CryptoBars: query params, pagination (≤ 10 pages), missing key
├── calendar.go         NEW   GET {Trading}/v3/calendar/XNYS?start&end&timezone=UTC
├── models.go           EDIT  Asset, Bar, CalendarDay, class constants
├── screener.go         EDIT  get(ctx, dataURL, …)
├── *_test.go           NEW/EDIT  httptest servers
└── mocks/client.go     REGEN

services/trading/internal/symbol/
├── symbol.go           NEW   Normalize, ErrInvalid (moved from watchlist/service.go)
└── symbol_test.go      NEW   the watchlist's table test, moved

services/trading/internal/watchlist/
├── service.go          EDIT  NormalizeSymbol → symbol.Normalize
├── model.go            EDIT  ErrInvalidSymbol = symbol.ErrInvalid
└── service_test.go     EDIT  TestNormalizeSymbol removed (moved)

services/trading/internal/bars/   (all stubs today)
├── model.go            Resolution, Period, Kind, Query, Window, Session, Bar, Result, errors, MaxBars
├── window.go           NEW   pure: ParseQuery, Resolve(query, kind, sessions, now), Round, check cap
├── window_test.go      NEW   table tests with fixed times and testdata/calendar_v3.json
├── calendar.go         NEW   Calendar interface: Sessions(ctx, from, to) — monthly fetch + cache
├── calendar_test.go    NEW
├── repository.go       Repository: Kind(ctx, symbol), Bars(ctx, symbol, kind, res, window); caches, sharing, stale, errors
├── repository_test.go  NEW
├── service.go          Service.Bars(ctx, symbol, rawQuery, now?) → Result
├── service_test.go     NEW   orchestration with mocked Repository and Calendar
├── dto.go              NEW   response DTO, Unix seconds, non-nil points
├── handler.go          List → Bars; error → status/code/Retry-After
├── handler_test.go
├── routes.go           GET /v1/instruments/{symbol}/bars, Chain(h, NoStore, RequireAuth(v))
├── module.go           fx.Module("bars", …)
├── testdata/           calendar_v3.json (recorded), bars_*.json fixtures, response goldens
└── mocks/              REGEN

services/trading/internal/config/config.go   EDIT  AlpacaTradingURL
services/trading/internal/app/app.go         EDIT  TradingURL into alpaca.Config; bars.Module
services/trading/cmd/server/main.go          EDIT  import _ "time/tzdata"
.env.example                                  RECREATE  all variables, ALPACA_TRADING_URL added
```

## Design

### sdk/alpaca

- `get(ctx, base, path, query, out)`: the existing function with the base URL as a parameter. On non-2xx: `&APIError{Status, Code, RetryAfter}`. `RetryAfter` per research R8, computed with `time.Now()`.
- `Asset(ctx, symbol) (Asset, error)`: `path.Escape(symbol)` in the URL; 404 → `ErrNotFound`. `Asset` has exported `Class`, `Exchange`, `Status` and an unexported data symbol (research R1).
- `StockBars(ctx, a Asset, timeframe string, start, end time.Time) ([]Bar, error)` and `CryptoBars(...)`: build the query (research R2), loop pages up to 10, read `bars[a.dataSymbol]`.
- `Calendar(ctx, start, end time.Time) ([]CalendarDay, error)`.
- The sdk returns Alpaca's end-inclusive results unchanged; the repository trims to `[from, to)`.

### Window resolution (`bars/window.go`, pure)

1. `ParseQuery(symbolRaw string, q url.Values, now time.Time) (Query, error)`: research R6, in this order: symbol, both/neither, period or resolution, window parts, `from < to`, `to <= now + 60s`.
2. `Resolve(q Query, kind Kind, sessions []Session, now time.Time) (Window, error)`: research R5 (unknown uses crypto rules).
3. `Round(w Window, res Resolution, kind Kind) Window`: research R3.
4. `w.Bars(res) > MaxBars` → `ErrWindowTooLarge`.

Sessions are passed in, so every rule is a table test with no mocks.

### Service (`bars/service.go`)

```text
q        := ParseQuery(symbol, query, now)
kind     := repo.Kind(ctx, q.Symbol)                         // asset cache
sessions := calendar.Sessions(ctx, around q / now)            // stocks only
w        := Round(Resolve(q, kind, sessions, now)); cap check
points   := repo.Bars(ctx, q.Symbol, kind, q.Resolution, w)  // Unknown → nil without a call
return Result{…, HasMore: len(points) > 0}
```

`now` comes from `time.Now()` in production; tests use `synctest`.

### Repository (`bars/repository.go`)

- `Kind`: asset cache (research R7); `us_equity` → Stock, `crypto` → Crypto, 404/other → Unknown.
- `Bars`: cache lookup by key; on miss, join or start the in-flight call; upstream via `StockBars`/`CryptoBars` with the cached asset; drop bars outside `[from, to)`; map to domain `Bar`; store; log `upstream bars fetched` at debug (symbol, resolution, count).
- On upstream error: serve any kept copy (log warn, status only); else `*APIError` 429 → `*BusyError{RetryAfter}`; otherwise `ErrUnavailable`.
- Eviction: insertion-order queue; when over the limit, drop the oldest.

### Calendar (`bars/calendar.go`)

`Sessions(ctx, from, to)` loads each `YYYY-MM` month touched (the resolver asks for the month of `to`/`now` and the one before), with the lifetimes in research R4, stale on failure.

### HTTP (`bars/dto.go`, `handler.go`, `routes.go`)

- Response per the contract: `period` is `*string` (null for explicit); `points` initialised to `[]`.
- Error mapping per data-model.md; `Retry-After` header on both 503s; messages from the contract examples; 500 logs the error with symbol, never the query string.
- Route: `GET /v1/instruments/{symbol}/bars` → `middleware.Chain(http.HandlerFunc(h.Bars), middleware.NoStore, middleware.RequireAuth(v))`.

### Fx

`bars.Module` provides the repository, calendar, service, handler and routes. `app.go` passes `TradingURL` into `alpaca.Config` and adds `bars.Module` after `instruments.Module`. `main.go` embeds `time/tzdata`.

## Testing

| Area | Cases |
|---|---|
| sdk | asset decode and 404; stock vs crypto query (feed, adjustment only for stocks; data symbol `BTC/USD`); end sent as given; 2+ pages followed; 10-page cap; missing symbol key → empty; fractional volume; calendar with offsets and missing pre/post; 429 with `Retry-After` and with only `X-RateLimit-Reset` |
| symbol | the watchlist's existing table, moved |
| window (fixed times, recorded calendar) | weekday pre-market, core, after-hours; before pre-market; Saturday; Monday holiday; early close (2026-11-27 ends 17:00 NY); 1W across a weekend and a holiday; explicit weekday window unchanged; explicit weekend window moved to Friday keeping length; crypto never moved; rounding per resolution and kind, including a DST day; every 400 code; 2,000 bars accepted, 2,001 refused |
| calendar | month fetch and reuse; current-month 1 h expiry; stale on failure; eviction |
| repository | class routing (us_equity, crypto, other); 404 → Unknown; bars hit within 1 h and miss after (synctest); new key per bar step; concurrent misses share one call; stale copy on error; 429 → BusyError with RetryAfter; eviction; bars outside the window dropped |
| service | orchestration order; Unknown skips bars; calendar only for stocks; hasMore |
| handler | both query styles; response golden; `hasMore:false` with `[]`; each status and code; `Retry-After`; no-store on 200, 400, 401, 503 |

## Order of work

1. Shared symbol package (move, watchlist unchanged); gate.
2. Config `ALPACA_TRADING_URL`, `.env.example`, tzdata import; gate.
3. sdk: `get` with base URL and `RetryAfter`; assets; bars; calendar; tests first; gate.
4. Domain model and `window.go`, tests first (record `testdata/calendar_v3.json` first); gate.
5. Calendar repository; bars repository; tests first; gate.
6. Service; handler, DTO, routes; tests first; gate.
7. Fx wiring; `make run` starts; quickstart §3.
8. Architecture doc: §6 — bars row Built with this contract; "Chart periods" and window rules Decided (session-based 1D/1W, rounding, 2,000 cap, caching); "Symbols" — crypto uses Alpaca's no-separator form (`BTCUSD`) for requests, the class comes from the assets endpoint, replacing the `BTC-USD` proposal. §6.1 — assets and the v3 calendar (`/v3/calendar/XNYS`) are on the trading host (`ALPACA_TRADING_URL`); crypto bars need keys; bars `end` is inclusive; 429 carries `X-RateLimit-Reset`. §12 — `ALPACA_TRADING_URL` Built.

## Risks

| Risk | Mitigation |
|---|---|
| v3 calendar shape differs from the docs (e.g. missing `post_end` on early closes) | Record a real response as the fixture before writing resolver tests; fall back to core times |
| IEX feed is thin: some 5-minute intervals have no bar, recent minutes may be delayed | Expected (spec Assumptions); gaps are left as gaps |
| A window ending in an in-progress week or day returns a partial bar | Expected; the bar starts inside the window |
| Memory: 500 entries × up to 2,000 bars | ≈ 72 MB worst case (research R7); one constant to lower |
| Rounding `to` up reports a future end | Documented in the contract; see Spec alignment |

## Complexity tracking

None.

## Gaps

- The spec needs the three amendments in *Spec alignment*, or the plan must change.
- The watchlist accepts `BTC-USD` while bars expects `BTCUSD`; the app should save the form it charts. Not enforced server-side (the watchlist checks format only).
