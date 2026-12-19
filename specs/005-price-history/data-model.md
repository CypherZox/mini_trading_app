# Data model: 005 Price history

Nothing is stored in Postgres. Everything below lives in memory in `internal/bars` (domain and caches) or `sdk/alpaca` (provider shapes).

## Domain (`internal/bars/model.go`)

### Resolution

| Value | Duration | Rounding (stocks) | Rounding (crypto) |
|---|---|---|---|
| `5Min` | 5 min | Unix multiple | Unix multiple |
| `30Min` | 30 min | Unix multiple | Unix multiple |
| `1Hour` | 1 h | Unix multiple | Unix multiple |
| `1Day` | 24 h (for the bar-count check) | New York midnight | UTC midnight |
| `1Week` | 7 days (for the bar-count check) | Monday, New York midnight | Monday, UTC midnight |

Any other string → `ErrInvalidResolution`. The string is sent to Alpaca as the `timeframe` unchanged (same spelling).

### Period

| Value | Resolution | Window rule |
|---|---|---|
| `1D` | `5Min` | stock: latest session; crypto: last 24 h |
| `1W` | `30Min` | stock: five latest sessions; crypto: last 7 days |
| `1M` | `1Hour` | last 1 calendar month |
| `3M` | `1Day` | last 3 calendar months |
| `1Y` | `1Day` | last 12 calendar months |
| `5Y` | `1Week` | last 60 calendar months |

Any other string → `ErrInvalidPeriod`. See research R5.

### Kind

`Stock`, `Crypto`, `Unknown`. Decided by the repository from the asset class (`us_equity` → Stock, `crypto` → Crypto, 404 or other class → Unknown). Unknown resolves windows with the crypto rules and returns no bars.

### Query (validated request)

| Field | Type | Rule |
|---|---|---|
| `Symbol` | string | `symbol.Normalize` (1–15 of letters, digits, `.`, `-`; upper-cased) |
| `Period` | `Period` or empty | set ⇔ explicit fields empty |
| `Resolution` | `Resolution` | from the period, or given |
| `From`, `To` | `time.Time` | explicit only; `From < To`; `To <= now + 60s` |

### Window

`From`, `To` (`time.Time`, `[From, To)`), after moving and rounding. `Bars()` = `ceil((To − From) / Resolution.Duration)`; must be ≤ 2,000 (`MaxBars`).

### Session (market timing, internal only)

| Field | Source |
|---|---|
| `Date` | calendar `date` |
| `Start` | `pre_start`, else `core_start` |
| `End` | `post_end`, else `core_end` |

Never returned to clients.

### Bar

| Field | Type | From Alpaca |
|---|---|---|
| `Time` | `time.Time` (start of the bar) | `t` |
| `Open`, `High`, `Low`, `Close` | float64 | `o h l c` |
| `Volume` | float64 | `v` (fractional for crypto) |
| `TradeCount` | int64 | `n` |
| `VWAP` | float64 | `vw` |

Invariant: `From <= Time < To`, ascending, no duplicate times.

### Result (service → handler)

`Symbol`, `Period` (or empty), `Resolution`, `Window`, `HasMore` (= `len(Bars) > 0`), `Bars`.

### Errors

| Error | HTTP | Code |
|---|---|---|
| `symbol.ErrInvalid` | 400 | `invalid_symbol` |
| `ErrInvalidQuery` | 400 | `invalid_query` |
| `ErrInvalidPeriod` | 400 | `invalid_period` |
| `ErrInvalidResolution` | 400 | `invalid_resolution` |
| `ErrInvalidWindow` | 400 | `invalid_window` |
| `ErrWindowTooLarge` | 400 | `window_too_large` |
| `*BusyError{RetryAfter}` | 503 | `market_data_busy` |
| `ErrUnavailable` | 503 | `market_data_unavailable` |
| anything else | 500 | `internal` |

## Caches (`internal/bars/repository.go`, `calendar.go`)

| Cache | Key | Lifetime | Max entries | On upstream failure |
|---|---|---|---|---|
| Bars | `(symbol, resolution, from, to)` after rounding | 1 h | 500, oldest out | serve expired copy |
| Assets | upper-case symbol | 24 h; not-found 1 h | 2,000, oldest out | serve expired copy |
| Calendar | `YYYY-MM` | past months 24 h; current month 1 h | 36, oldest out | serve expired copy |

Concurrent misses for one bars key share one upstream call.

## Provider shapes (`sdk/alpaca`, never exported further)

- `Asset{Class, Exchange, Status, dataSymbol}`; `ClassUSEquity = "us_equity"`, `ClassCrypto = "crypto"`; `ErrNotFound` on 404.
- `Bar{T time.Time; O, H, L, C, V, VW float64; N int64}`.
- `CalendarDay{Date string; PreStart, CoreStart, CoreEnd, PostEnd *time.Time}`.
- `APIError{Status int; Code string; RetryAfter time.Duration}`.

## Response DTO (`internal/bars/dto.go`)

See [`contracts/bars.openapi.yaml`](contracts/bars.openapi.yaml). Times are Unix seconds (`int64`); `period` is `null` for explicit windows; `points` is never `null`.
