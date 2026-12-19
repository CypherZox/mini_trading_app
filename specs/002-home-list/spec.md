# Feature 002: Home list (watchlist + most active)

**Status:** Draft · **Created:** 2026-12-18 · **Depends on:** `specs/00-architecture.md` (§4 layers, §6 REST), feature 003 (watchlist + auth); prices from feature 001
**DTOs:** [`dtos.md`](./dtos.md) · **Plan:** [`plan.md`](./plan.md)

## Summary

The user sees a list of **24 symbols**: their watchlist first, then the most active US stocks to fill the rest.

```
len(watchlist) + len(mostActive) = 24
```

The list returns symbols and their ranking only. Live prices come from `/v1/stream` (feature 001).

This is a testing app with **one user**, but the code doesn't special-case that: the auth layer resolves the user from the token, as for any user, and this feature reads that user's watchlist.

## Clarifications

### Session 2026-12-18
- Q: Display names? → A: **Symbols only.** No name field.
- Q: Watchlist above 24? → A: **The watchlist is capped at 24.** Adding a 25th symbol is refused.
- Q: Watchlist order on the list? → A: **Newest added first.**
- Q: Previous close in this feature? → A: **No.** The list returns symbols and ranking only.

## User scenarios

### Story 1: Watchlist first, most active fills the rest (P1)

**Acceptance**
1. **Given** a watchlist of 5 symbols, **then** the list has those 5 first (newest added first), followed by 19 most-active symbols.
2. **Given** an empty watchlist, **then** the list has 24 most-active symbols.
3. **Given** a full watchlist (24 symbols), **then** the list has the 24 watchlist symbols and no most-active ones, and the screener isn't called.
4. **Given** `NVDA` is in the watchlist **and** in the most-active results, **then** it appears **once**, in the watchlist section, with its most-active stats attached, and the most-active section still fills up to 24 in total.

### Story 2: The list still works when Alpaca's screener fails (P2)

**Acceptance**
1. **Given** the screener request fails and a cached result exists, **then** the cached result is used.
2. **Given** it fails with no cache, **then** the response holds the watchlist only, with a warning `most_active_unavailable`, and status `200`.

## Requirements

### Endpoint
- **FR-001** `GET /v1/instruments` returns the home list. It requires auth (00-architecture §6); the user comes from the token.
- **FR-002** Order: watchlist symbols first, **newest added first** (`created_at` descending); then most-active symbols in rank order.

### Building the list
- **FR-010** Read the user's watchlist: `w` symbols (0 ≤ `w` ≤ 24).
- **FR-011** If `w = 24`, return the watchlist and skip the screener.
- **FR-012** Otherwise call Alpaca with a fixed size:
  `GET https://data.alpaca.markets/v1beta1/screener/stocks/most-actives?by=volume&top=24`.
  `top=24` always gives enough distinct symbols: at most `w` of them can overlap the watchlist, leaving at least `24 − w`.
- **FR-013** Remove screener symbols already in the watchlist, then take the first `24 − w` of what's left.
- **FR-014** A watchlist symbol that also appears in the screener result gets the screener's `rank`, `volume` and `tradeCount`. Otherwise `mostActive` is `null`.
- **FR-015** `rank` is the 1-based position in Alpaca's `most_actives` array.

### Watchlist cap
- **FR-020** Moved to feature 003 (watchlist + auth): `PUT /v1/watchlist/{symbol}` refuses a 25th symbol with `409 watchlist_full`. This feature relies on the watchlist never holding more than 24 symbols.

### Caching and limits
- **FR-030** Cache the screener response for **60 seconds**. Alpaca allows 200 calls a minute across all users (§6.1).
- **FR-031** Return Alpaca's `last_updated` as `mostActiveAsOf`, so the client can show how old the ranking is. It's computed from SIP data and reflects the previous session until the market opens.

### Errors
- **FR-040** Screener failure: use the cache if present, otherwise return the watchlist only with warning `most_active_unavailable` (status 200).
- **FR-041** Watchlist read failure: `500` with the standard error shape. The list isn't returned without the watchlist, because that would hide the user's own symbols.
- **FR-042** Missing or invalid token: `401` with code `unauthorized`, from the auth layer.
- **FR-043** Alpaca field names and keys never appear in responses or logs.

## Edge cases
- The screener returns fewer than 24 symbols: return what it has; the list is shorter than 24.
- The watchlist changes between requests: the next request reflects it. The 60-second cache applies only to the screener, never to the watchlist.

## Success criteria
- **SC-001** For any watchlist size `w`, the list has `min(24, w + available most-active)` items and no duplicates.
- **SC-002** At most one Alpaca call per request; zero when the screener is cached or the watchlist is full.
- **SC-003** The list still loads when the screener is down.

## Dependencies
- **Feature 003 (watchlist + auth), built first:** supplies the user from the token and the user's watchlist symbols, newest first. See `plan.md` §4 for the exact interface.

## Out of scope
- Live prices (feature 001).
- Display names (symbols only).
- Previous close and change values.
- Ranking by trade count (`by=trades`).
- Filtering leveraged ETFs or low-priced stocks: the list is Alpaca's ranking as-is.

## Notes
- **Stream budget:** 24 list symbols leave 6 of Alpaca's 30 stream symbols for other screens, such as a stock detail screen for a symbol outside the list.
