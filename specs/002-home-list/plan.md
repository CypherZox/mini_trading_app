# Implementation plan: 002 Home list (watchlist + most active)

**Spec:** [`spec.md`](./spec.md) · **DTOs:** [`dtos.md`](./dtos.md) · **Contract:** [`contracts/instruments.openapi.yaml`](./contracts/instruments.openapi.yaml)
**Research:** [`research.md`](./research.md) · **Data model:** [`data-model.md`](./data-model.md) · **Quickstart:** [`quickstart.md`](./quickstart.md)
**Status:** Plan, not started · **Blocked by:** 003 Watchlist + auth (see Prerequisites)

## 1. Summary

Add `GET /v1/instruments`, which returns up to 24 symbols: the user's watchlist (newest first), then Alpaca's most active stocks to fill the rest. The instruments service merges two sources:
- the watchlist, read through an interface that 003 implements
- Alpaca's screener, read through a cached repository backed by a new `sdk/alpaca` client

No prices are involved; those come from feature 001.

## 2. Technical context

| | |
|---|---|
| Language | Go 1.27 (`go.mod`) |
| HTTP | `net/http` `ServeMux` patterns, routes provided as `httpx.Route` into the `routes` Fx group |
| DI | Uber Fx, one `Module` per feature, registered in `internal/app/app.go` |
| Logging | Zap |
| Mocks | `go.uber.org/mock` (`mockgen`), generated into each feature's `mocks/` folder |
| New dependency | None. Concurrent cache misses are handled with a standard-library mutex (research R1). Handler tests compare against JSON fixtures, so no OpenAPI validator is needed (research R2) |
| Upstream | Alpaca `GET /v1beta1/screener/stocks/most-actives` on `data.alpaca.markets` |
| Limits | 200 Alpaca REST calls a minute across all users → 60-second cache |

## 3. Architecture check (00-architecture.md)

| Rule | How this plan complies |
|---|---|
| The client only talks to backend-service; keys stay on the backend | The Alpaca key and secret are read in `config`, used only in `sdk/alpaca` |
| Handler → service → repository layers | Handler decodes/encodes; service holds the merge rule; repository owns Alpaca access and caching |
| Interface + private struct + `NewX` per layer | Yes, for every new type |
| One Fx module per feature | `instruments.Module` |
| `pkg/` never imports `services/` | The Alpaca client lives in `sdk/`, not `pkg/` |
| Provider types stay in `sdk/alpaca` | The repository maps `alpaca.MostActivesResponse` to `instruments.Ranking` before returning |
| Standard error shape, `X-Request-ID` | `httpx.WriteError` |
| No secrets in logs | The client never logs headers or full URLs |

No violations to justify.

### Constitution check (v1.0.0)

Checked before Phase 0, and again after Phase 1.

| Principle | Result |
|---|---|
| I. Layered design | Pass. Handler → service → repository; the merge rule is in the service |
| II. Interfaces and DI | Pass. Interface + private struct + `NewX`; `instruments.Module`; mocks from `mockgen`; the cache lives in the repository struct, not in package state |
| III. Explicit boundaries | Pass. Alpaca is reached only through `sdk/alpaca`; its types stop at the repository; the watchlist is read through a consumer-side interface |
| IV. Focused testing | Pass. Tests cover `merge`, the cache, the SDK's error mapping and the handler; a fake clock is used; Alpaca is never called |
| V. Security and user data | Pass. The route requires a token; the user ID comes from the token; keys come from the environment and are never logged |
| VI. Traceability | Pass. Shared middleware, `middleware.Chain`, shared error shape |
| VII. Resilient live data | Not applicable: no live data in this feature |
| VIII. Simplicity | **Fixed in this plan.** The draft used `singleflight`, which made `golang.org/x/sync` a direct dependency, and contract-validated tests, which need an OpenAPI library the plan didn't list. Both are replaced with the standard library (research R1, R2) |
| Workflow 3: a contract change updates the architecture spec in the same change | **Fixed in this plan.** `00-architecture.md` §6 still says `GET /v1/instruments` comes from Alpaca assets and snapshots. Step 7 of §8 updates it |

No exceptions remain, so Complexity Tracking is empty.

## 4. Prerequisites (from 003 Watchlist + auth)

002 doesn't start until 003 provides these. They are the **only** things 002 uses from it.

| Need | Expected from 003 |
|---|---|
| User on the request | Route middleware (e.g. `middleware.RequireAuth`) that rejects missing or invalid tokens with `401 unauthorized`, plus `middleware.UserID(ctx) (string, bool)` |
| Watchlist read | A method returning the user's symbols **newest added first**, at most 24: `Symbols(ctx context.Context, userID string) ([]string, error)` |

002 declares its own consumer-side interface for the second point, so it doesn't import the watchlist package's internals:

```go
// instruments/service.go
type WatchlistReader interface {
	Symbols(ctx context.Context, userID string) ([]string, error)
}
```

`app.go` binds 003's watchlist service to it:
```go
fx.Provide(fx.Annotate(
	func(s watchlist.Service) instruments.WatchlistReader { return s },
)),
```

## 5. Project structure

```
backend-service/
├── sdk/alpaca/
│   ├── client.go            EDIT  Client interface, NewClient(cfg), shared request helper, APIError
│   ├── models.go            EDIT  MostActivesResponse, MostActive
│   ├── screener.go          NEW   MostActives(ctx, by, top)
│   └── client_test.go       NEW   httptest server: headers, query, decoding, error mapping
├── services/trading/internal/
│   ├── config/config.go     EDIT  ALPACA_API_KEY, ALPACA_SECRET_KEY (required), ALPACA_DATA_URL
│   ├── app/app.go           EDIT  provide alpaca.Client; bind WatchlistReader; add instruments.Module
│   └── instruments/
│       ├── model.go         EDIT  domain types: Section, Item, MostActive, Ranking, List
│       ├── dto.go           NEW   response types (dtos.md §2) and toResponse(List)
│       ├── repository.go    EDIT  RankingRepository: Alpaca call + 60s cache behind a mutex
│       ├── service.go       EDIT  Service.HomeList; WatchlistReader; pure merge()
│       ├── handler.go       EDIT  Handler.List
│       ├── routes.go        EDIT  GET /v1/instruments behind RequireAuth
│       ├── module.go        EDIT  fx.Module("instruments", …)
│       ├── merge_test.go    NEW   table tests for merge()
│       ├── repository_test.go NEW cache and fallback behaviour against a fake Alpaca
│       ├── handler_test.go  EDIT  status codes, body shape, warnings (mocked service)
│       ├── testdata/        NEW   JSON fixtures for handler tests, matching the contract
│       └── mocks/           GEN   Service, RankingRepository, WatchlistReader
└── .env.example             EDIT  add ALPACA_API_KEY=, ALPACA_SECRET_KEY=, ALPACA_DATA_URL=

specs/002-home-list/contracts/instruments.openapi.yaml   NEW
```

## 6. Design

### 6.1 Config
```go
AlpacaAPIKey    string // ALPACA_API_KEY, required
AlpacaSecretKey string // ALPACA_SECRET_KEY, required
AlpacaDataURL   string // ALPACA_DATA_URL, default https://data.alpaca.markets
```
`config.Load` reports missing keys together with the other errors, as it already does. Startup fails fast without keys.

### 6.2 `sdk/alpaca`
```go
type Config struct { DataURL, APIKey, SecretKey string; Timeout time.Duration } // Timeout default 5s

type Client interface {
	MostActives(ctx context.Context, by string, top int) (MostActivesResponse, error)
}

type APIError struct { Status int; Code string } // Code from Alpaca's body when present; body text is never logged
```
- Every request sets `APCA-API-KEY-ID` and `APCA-API-SECRET-KEY`.
- A non-2xx status becomes `*APIError`; transport errors are wrapped.
- 001 adds its stream and quote methods to the same client later.

### 6.3 Domain model (`instruments/model.go`)
```go
type Section string // "watchlist" | "most_active"

type MostActive struct { Rank int; Volume, TradeCount int64 }

type Ranking struct {
	AsOf    time.Time
	Entries []RankEntry // in Alpaca's order; Rank = index + 1
}
type RankEntry struct { Symbol string; Volume, TradeCount int64 }

type Item struct { Symbol string; Section Section; MostActive *MostActive }

type List struct {
	Items          []Item
	MostActiveAsOf *time.Time
	Warnings       []string // "most_active_unavailable"
}
```

### 6.4 Repository: `RankingRepository`
```go
type RankingRepository interface {
	MostActive(ctx context.Context) (Ranking, error)
}
```
- Calls `client.MostActives(ctx, "volume", 24)`.
- **Cache:** keep the last good `Ranking` and when it was fetched. Within 60 seconds, return it with no call.
- **Concurrent misses:** a `sync.Mutex` is held while checking and refreshing the cache. A request that arrives during a refresh waits, then reads the fresh cache, so requests at the same moment share one upstream call. The wait is bounded by the client's 5-second timeout (research R1).
- **On failure:** if a cached ranking exists, however old, return it and log a warning. Otherwise return the error.
- The clock is injected (`now func() time.Time`) so tests can move past the TTL without sleeping.

### 6.5 Service: the merge rule
```go
const HomeListSize = 24

type Service interface {
	HomeList(ctx context.Context, userID string) (List, error)
}
```
`HomeList`:
1. `symbols, err := watchlist.Symbols(ctx, userID)`. On error, return it; the handler sends 500 (FR-041).
2. If `len(symbols) >= HomeListSize`, return the first 24 as watchlist items. Don't call the repository (FR-011).
3. `ranking, err := repo.MostActive(ctx)`. On error, return the watchlist only, with warning `most_active_unavailable` (FR-040).
4. `return merge(symbols, ranking, HomeListSize)`.

`merge` is a pure function, which is where most of the tests go:
- Index the ranking by symbol for the watchlist lookups (FR-014).
- Watchlist items first, in the given order.
- Then ranking entries not in the watchlist, in rank order, until 24 items (FR-013).
- `MostActiveAsOf = ranking.AsOf`.

### 6.6 Handler and route
- `GET /v1/instruments` → `middleware.Chain(http.HandlerFunc(h.List), middleware.RequireAuth(...))`
- `List`: read the user ID from context (if missing, that's a wiring bug: 500), call the service, map with `toResponse`, `WriteJSON(200)`.
- `toResponse` turns `MostActiveAsOf` into milliseconds or `null`, and always sends `warnings` as an array (`[]`, never `null`).

### 6.7 Contract
`contracts/instruments.openapi.yaml` describes `GET /v1/instruments`: the 200 body from dtos.md §2, plus 401 and 500 with the shared error schema and the `X-Request-ID` header. It is documentation and is not loaded by tests. Handler tests compare responses with JSON fixtures that match it (research R2).

## 7. Testing

| Layer | Test | Covers |
|---|---|---|
| `merge` | Table tests: `w` = 0, 5, 24; full overlap; partial overlap; screener shorter than needed; ordering; rank attached to watchlist items | FR-002, FR-010–015, SC-001 |
| Service | Mocked reader and repository: `w = 24` skips the repository; repository error gives the warning; watchlist error is returned | FR-011, FR-040, FR-041, SC-002 |
| Repository | `httptest` fake Alpaca + fake clock: one call within 60s; refetch after; concurrent calls share one upstream request; failure with cache returns cache; failure without cache returns error | FR-030, FR-040, SC-002 |
| SDK | `httptest`: both key headers sent; `by` and `top` in the query; nanosecond `last_updated` decodes; 401, 429 and 500 become `*APIError` | 6.2 |
| Handler | Mocked service: 200 shape, `warnings: []`, `mostActiveAsOf: null`, 500 on error; bodies compared with JSON fixtures in `testdata/` that match the contract | FR-001, FR-041, FR-043 |

All tests run with `make test` (`go test -race ./...`). No test calls the real Alpaca.

## 8. Order of work

1. Contract: write `instruments.openapi.yaml`, review it against dtos.md.
2. Config + `sdk/alpaca` client and its tests.
3. Domain model, `merge` and its table tests (written first, failing).
4. Repository with cache, and its tests.
5. Service and its tests.
6. Handler, routes, module, `app.go` wiring, handler tests.
7. Update `00-architecture.md` §6: `GET /v1/instruments` returns the home list from the watchlist and Alpaca's screener, with a link to this contract (constitution workflow 3).


Steps 2–5 don't need 003 and can start before it lands. Step 6 does.

## 9. Risks

| Risk | Mitigation |
|---|---|
| The screener reflects the previous session until the market opens | Expected; `mostActiveAsOf` lets the client show the ranking's age |
| The screener lists symbols the IEX stream rarely quotes | Handled by 001's REST backfill |
| `401`/`403` from Alpaca if the plan doesn't include the screener | Checked on 2026-12-17: the account's keys returned the screener (research R3). Still logged as `APIError` with status, no secrets |
| A stale cache served indefinitely if Alpaca stays down | Acceptable for a test app; the log warning shows it. Add a maximum age later if needed |
| 003's interfaces differ from §4 | §4 is the agreement; settle it in 003's plan |

## Complexity tracking

Empty: no constitution exceptions.

## 10. Out of scope
Display names, previous close, prices, ranking by trade count, filtering ETFs or low-priced stocks, the watchlist cap (003).
