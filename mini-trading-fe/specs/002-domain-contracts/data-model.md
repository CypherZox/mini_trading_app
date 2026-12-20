# Data Model: Domain Entities

All entities are read-only and live in `src/domain/`. Nullable fields are marked `?null`.

| Entity | Fields | Source |
|---|---|---|
| `InstrumentSymbol` | Validated upper-case text. Only `normalizeSymbol` creates one | Backend `symbol.go` |
| `Instrument` | `symbol`, `section` (`watchlist`, `most_active`), `mostActive` ?null | Instruments |
| `MostActive` | `rank`, `volume`, `tradeCount` | Instruments |
| `InstrumentList` | `items` in backend order, `mostActiveAsOf` ms ?null, `warnings` | Instruments |
| `WatchlistItem` | `symbol`, `addedAt` ms | Watchlist |
| `Watchlist` | `items` in backend order | Watchlist |
| `LiveQuote` | `symbol`, `price`, `basis` (`trade`, `quote`), `bid` ?null, `ask` ?null, `previousClose` ?null, `asOf` ms, `sentAt` ms, `source` (`ws`, `api`) | Stream |
| `PriceChange` | `absolute` ?null, `percentage` ?null | Derived |
| `Bar` | `time` s, `open`, `high`, `low`, `close`, `volume` (may be fractional), `tradeCount`, `vwap` | Bars |
| `HistoryWindow` | `resolution`, `from` s inclusive, `to` s exclusive | Bars |
| `BarsPage` | `HistoryWindow` plus `symbol`, `period` ?null, `hasMore`, `points` | Bars |

`HistoryPeriod`: `1D`, `1W`, `1M`, `3M`, `1Y`, `5Y`.

`HistoryResolution`: `1Min`, `5Min`, `30Min`, `1Hour`, `1Day`, `1Week`. The backend accepts `1Min`
only in an explicit window and never chooses it for a period.

## Time units

`UnixMilliseconds` and `UnixSeconds` are distinct types over `number`. `ms` and `s` above show
which one a field uses. Arithmetic gives a plain `number`, which has to be labelled again with
`unixMilliseconds()` or `unixSeconds()`. That makes every unit decision visible.
