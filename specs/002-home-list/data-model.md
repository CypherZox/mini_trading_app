# Feature 002: Data model

Nothing is stored by this feature. It reads the watchlist (feature 003) and Alpaca's screener, and keeps one cached ranking in memory. Go definitions are in [`plan.md`](./plan.md) §6.3; JSON shapes are in [`dtos.md`](./dtos.md).

## Entities

| Entity | Fields | Source | Rules |
|---|---|---|---|
| **Ranking** | `AsOf`, `Entries` | Alpaca screener, mapped in the repository | At most 24 entries, in Alpaca's order. `AsOf` is Alpaca's `last_updated` |
| **RankEntry** | `Symbol`, `Volume`, `TradeCount` | One `most_actives` element | Rank is its position + 1 (FR-015) |
| **Watchlist symbols** | `[]string` | `WatchlistReader.Symbols`, from feature 003 | 0 to 24 symbols, newest first, no duplicates. Feature 003 enforces this |
| **Item** | `Symbol`, `Section`, `MostActive` | Built by `merge` | `Section` is `watchlist` or `most_active`. `MostActive` is set when the symbol is in the ranking, otherwise `nil` (FR-014) |
| **List** | `Items`, `MostActiveAsOf`, `Warnings` | Returned by the service | At most 24 items, no duplicate symbols (SC-001). `MostActiveAsOf` is `nil` when the ranking wasn't used |

## Cache state (repository)

```
empty ──fetch ok──▶ fresh (< 60 s) ──time passes──▶ expired
                      ▲                                │
                      └──────────fetch ok──────────────┤
                                                       └─fetch fails─▶ serve expired value, log a warning
empty ──fetch fails──▶ error (the service returns the watchlist with warning most_active_unavailable)
```

## Merge rule

| Watchlist size `w` | Screener called | Result |
|---|---|---|
| 24 | No | 24 watchlist items, `MostActiveAsOf = nil` |
| 0–23, screener ok | Yes, or cached | `w` watchlist items, then up to `24 − w` ranking entries not in the watchlist, in rank order |
| 0–23, screener down, no cache | Tried | `w` watchlist items, warning `most_active_unavailable`, status 200 |
| Any, watchlist read fails | No | Error, so the handler sends 500 (FR-041) |
