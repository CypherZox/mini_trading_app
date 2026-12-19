# Research: 005 Price history

Checked against the live paper account on 2026-12-19 (through the Alpaca MCP tools, never from tests) and Alpaca's endpoint reference.

## R1. Crypto symbols: our form vs Alpaca's

**Observed.**

- `GET /v2/assets/BTCUSD` → 200, `"symbol": "BTC/USD"`, `"class": "crypto"`. `GET /v2/assets/BTC/USD` returns the same asset.
- `GET /v1beta3/crypto/us/bars?symbols=BTCUSD` → 400 `invalid symbol: BTCUSD does not match ^[A-Z]+x?/[A-Z]+$`.
- `symbols=BTC/USD` → 200, bars keyed `"BTC/USD"`.
- `GET /v2/assets/BRK.B` → `"symbol": "BRK.B"`, `"class": "us_equity"`. Stock bars take `BRK.B` as is.

**Decision.** The API takes symbols without a separator (`BTCUSD`), the form the spec fixes. `sdk/alpaca.Asset` returns an opaque value: exported `Class`, `Exchange`, `Status`, and an unexported data symbol copied from the asset's `symbol` field. `StockBars` and `CryptoBars` take that `Asset` and send its data symbol, and read the result from the `bars` map under that key. Nothing outside `sdk/alpaca` sees `BTC/USD`.

**Rationale.** The asset endpoint already knows the exact pair, so we never split `BTCUSD` ourselves (that would break on pairs like `USDCUSD` or 4-letter bases).

**Alternatives.** Splitting `XXXUSD` by suffix (fragile); accepting `BTC-USD` as the architecture proposed (the spec chose `BTCUSD`; the watchlist accepts both, so the app must use one); exposing the Alpaca symbol to the repository (violates "symbol formats never leave sdk/alpaca").

## R2. Bars endpoints and edge behaviour

| | Stocks | Crypto |
|---|---|---|
| Path (data host) | `/v2/stocks/bars` | `/v1beta3/crypto/us/bars` |
| Fixed query | `feed=iex`, `adjustment=split` | none |
| Common query | `symbols=<one>`, `timeframe`, `start`, `end` (RFC 3339), `limit=10000`, `sort=asc`, `page_token` | same |
| Keys | required | required |

- **`end` is inclusive.** Crypto 1Hour from 00:00Z to 02:00Z returned three bars, including 02:00Z. The sdk sends `end = to` and the repository drops any bar with `t >= to`, so our window is `[from, to)`.
- **Bar fields**: `t` RFC 3339 (nanosecond precision allowed), `o h l c vw` float64, `v` float64 (crypto volume is fractional, e.g. `0.108155845`), `n` int64. Decode `v` as float64 for both kinds.
- **Missing key**: when nothing traded, the symbol key is absent from `bars`. Treat as no bars.
- **Pagination**: `next_page_token` is `null` or a string. Follow it, at most 10 pages; at the cap, log (path, pages) and return what was read. With the 2,000-bar cap and `limit=10000`, one page is the normal case.

## R3. Bar timestamps and rounding

**Observed.**

- Stock `1Day` bars: `t = 2026-12-14T05:00:00Z` (New York midnight, EST). `1Week`: `2026-11-23T05:00:00Z`, `…-30T05:00Z`, … (Mondays, New York midnight).
- Crypto `1Day`: `2026-12-14T00:00:00Z` (UTC midnight). `1Week`: Mondays `00:00Z`.
- A weekly bar starting before `end` is returned even when its week runs past `end` (in-progress week).

**Decision.** Round `from` down and `to` up to the resolution, per kind:

| Resolution | Stocks | Crypto |
|---|---|---|
| 5Min, 30Min, 1Hour | Unix-time multiple of the resolution | same |
| 1Day | midnight `America/New_York` | midnight UTC |
| 1Week | Monday midnight `America/New_York` | Monday midnight UTC |

Intraday rounding in Unix time equals New York rounding because New York's offset is a whole number of hours. Day and week rounding uses `time.Date` in the New York location so DST days (23 or 25 hours) are correct; this is why `time/tzdata` is embedded.

**Rationale.** Rounding to the provider's own bar grid makes every bar either fully inside or outside the window, keeps cache keys stable within a bar (the spec's "same window until the current bar ends"), and makes scroll-back windows tile without overlap.

## R4. Market calendar (v3)

`GET {TradingURL}/v3/calendar/XNYS?start=YYYY-MM-DD&end=YYYY-MM-DD&timezone=UTC` → `{"market": {...}, "calendar": [{"date", "pre_start", "pre_end", "core_start", "core_end", "post_start", "post_end", ...}]}`.

- Only `date`, `core_start`, `core_end` are required by the schema. **Decision**: a session is `[pre_start, post_end)`; if either is missing, fall back to `core_start` / `core_end` for that day.
- Closed days (weekends, holidays) are absent.
- Early closes: the v2 calendar for 2026-11-27 shows `close 13:00`, `session_close 1700`; 2026-11-26 (Thanksgiving) is absent. The v3 `post_end` is expected to be `17:00 New York` on that day. A recorded v3 response is captured as a test fixture during implementation (`testdata/calendar_v3.json`) before the resolver tests rely on it.
- Times are ISO 8601 with offsets; with `timezone=UTC` they come as `Z`. Decode with `time.Time` (RFC 3339) either way.
- Fetch one calendar month per call. Cache: past months 24 hours, the current month 1 hour, at most 36 months kept (oldest evicted). On failure, serve the cached month even if expired; with nothing cached, the stock request fails as unavailable.

## R5. Window rules

| Period | Resolution | Stock window | Crypto window |
|---|---|---|---|
| 1D | 5Min | latest session with `pre_start <= now`: `[pre_start, min(post_end, now))` | `[now − 24h, now)` |
| 1W | 30Min | five latest such sessions: `[pre_start of oldest, min(post_end of newest, now))` | `[now − 7d, now)` |
| 1M | 1Hour | `[now − 1 month, now)` (calendar months, `AddDate`) | same |
| 3M | 1Day | `[now − 3 months, now)` | same |
| 1Y | 1Day | `[now − 12 months, now)` | same |
| 5Y | 1Week | `[now − 60 months, now)` | same |

Then round (R3). Sessions are looked up in the calendar months covering the window (the current and previous month suffice: no market closure lasts more than a few days).

**Explicit stock window** `[from, to)`: if it overlaps no session, `to' = post_end` of the latest session with `post_end <= to`, `from' = to' − (to − from)`; then round. Crypto windows are never moved.

**Largest period window** after rounding: 1M at 1Hour ≈ 31 × 24 + 1 = 745 bars; 1W at 30Min across a holiday weekend ≈ 9 × 48 = 432. All under 2,000.

## R6. Request validation

Exactly one of `period` or (`resolution`, `from`, `to`):

| Problem | Code |
|---|---|
| both, or neither | `invalid_query` |
| unknown `period` | `invalid_period` |
| unknown `resolution` | `invalid_resolution` |
| a window with a missing part; `from`/`to` not integers; `from >= to`; `to > now + 60s` | `invalid_window` |
| `ceil((to − from) / resolution) > 2000` after rounding | `window_too_large` |
| symbol format | `invalid_symbol` |

`to > now + 60s` is refused rather than cut (60 seconds absorbs clock skew between phone and server). See plan §Spec alignment.

## R7. Caching

**Bars.** Key `(symbol, resolution, from, to)` after rounding. Every entry lives 1 hour. Because `to` is rounded up to the resolution, a window ending now keeps the same key until the current bar ends, then gets a new key, so recent data refreshes each bar without a special rule; for 1Day and 1Week the 1-hour lifetime is the bound. At most 500 entries; when full, the oldest-inserted is evicted. Concurrent misses for the same key share one upstream call (a map of in-flight calls with a done channel; standard library only, `golang.org/x/sync/singleflight` not added). An expired entry is kept until evicted so it can be served during an outage.

**Assets.** Key: our upper-case symbol. 24 hours; a 404 is cached as "not found" for 1 hour. At most 2,000 entries.

**Worst-case memory**: 500 × 2,000 bars × ~72 bytes ≈ 72 MB; typical entries hold under 800 bars (~30 MB). Acceptable for this deployment; the limit is one constant.

## R8. Provider failure and rate limits

- Alpaca documents 429 with `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset` (Unix epoch). `Retry-After` is not documented. **Decision**: `APIError` gains `RetryAfter time.Duration`, set from `Retry-After` (seconds) if present, else `X-RateLimit-Reset − now`, clamped to 1–60 s; otherwise 0.
- On any upstream error: serve a cached copy (fresh or expired) if one exists, and log at warn with status only (no URL, no query). Otherwise:
  - 429 → `ErrBusy{RetryAfter}` → HTTP 503 `market_data_busy`, `Retry-After` = the upstream value or 10 s.
  - anything else (5xx, network, timeout, 401/403) → `ErrUnavailable` → HTTP 503 `market_data_unavailable`, `Retry-After: 5`.
- 401/403 from Alpaca are logged at error (a key problem), still shown to the client as unavailable.

## R9. Rate budget

Market data API: 200 calls/min per account on the free plan, shared by:

| Caller | Calls/min |
|---|---|
| Home list screener (002) | ≤ 1 (60 s cache) |
| Live-price backfill (001, planned) | ≤ 30 |
| Bars (this feature) | 1 per distinct uncached chart; repeats within an hour cost 0 |

One bars request is one market data call (2,000-bar cap, `limit=10000`). Assets and the calendar are Trading API calls (separate 200/min budget) and are cached (24 h, and 1 h–24 h per month). With one user (feature 003's single-user decision) the budget is far from binding.

## R10. Unknown and unsupported assets

`GET /v2/assets/{symbol}` 404 → not found → 200 with empty `points`, `hasMore: false`. A class other than `us_equity` or `crypto` (e.g. `us_option`) or `status != active` with no data is treated the same way: empty. The reported window for an unknown symbol uses the crypto (trailing) rules, since no calendar applies.

## R11. Shared symbol rule

`watchlist.NormalizeSymbol` (1–15 of `A–Z a–z 0–9 . -`, not dots only, upper-cased) moves to a new package `services/trading/internal/symbol` as `symbol.Normalize` with `symbol.ErrInvalid`. `watchlist.ErrInvalidSymbol` becomes `= symbol.ErrInvalid`, so `errors.Is` still matches and watchlist behaviour and tests are unchanged apart from the moved table test.
