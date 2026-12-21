# Contract: Chart History

## Period history

Reuse `usePriceHistory(symbol, period)` and `historyQueryOptions`.

| Request | Query |
|---|---|
| First page | `period` only. Detail opens with `period=1D` |
| Older page | `resolution`, `before` from the oldest returned page's `from` |

The exclusive cursor retrieves up to 200 older candles across gaps. The hook exposes `oldestFrom`
and `isFetching`. It queues one scroll during a refresh, discarding it on blur or selection change.
`loadOlder()` returns void. It uses `fetchNextPage({ cancelRefetch: false })` once idle.
The chart uses the cursor to identify the request. A non-progressing page or changed resolution
raises `history_not_older`. Merging keeps one candle per time with the newer page taking precedence.

## Explicit windows

Used only for current-bucket bootstrap, weekly constituents, correction repair and reconnect repair.

```text
queryKeys.barWindow(symbol, resolution, from, to)
  → ['bars', symbol, resolution, from, to]
```

| Input | Rule |
|---|---|
| `resolution` | `1Min` for intraday constituents and minute recovery. `1Day` for the current week |
| `from`, `to` | Unix seconds, `from < to`, `to` not after now |
| Length | At most 2,000 aligned bars |

`HistoryApi.getBars` remains the only REST entry. Query owns cache, retry and cancellation. Window results are not copied into Zustand.

## Pagination trigger

The renderer reports `barsBefore`. Application code calls `loadOlder` when `barsBefore < 10`, subject to the guards in [chart.md](./chart.md). Empty first windows with `hasOlder=true` use an explicit Load older action instead of a pan trigger.
