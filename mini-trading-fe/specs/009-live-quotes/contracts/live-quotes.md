# Contract: Live Quotes

## Hooks

| Hook | Returns |
|---|---|
| `useQuoteSubscriptions(symbols, active)` | Nothing. Subscribes while mounted and `active`. Call it once per list, not per row |
| `useLiveQuote(symbol)` | `{ status, quote, error }` |
| `usePriceChange(symbol)` | `{ absolute, percentage }`, unrounded; null when unknown |
| `useConnectionStatus()` | `{ status, error }` of the app's connection |
| `useUpstreamStatus()` | `unknown`, `live`, `reconnecting` or `unavailable` |

## Quote status

| `status` | Meaning | `quote` |
|---|---|---|
| `idle` | Nobody asked for the symbol | null |
| `loading` | Waiting for the first price | null |
| `success` | The latest price | Present |
| `error` | No price is coming; see `error.code` | The last price, or null |

| `error.code` | Meaning |
|---|---|
| `symbol_unavailable` | The market data source has no price for it |
| `symbol_limit` | The backend's shared capacity is used up |
| `invalid_symbol` | The backend refused the symbol |

## `createLiveQuotes({ connection, store, scheduleFrame })`

| Operation | Meaning |
|---|---|
| `acquire(symbols)` | Adds a consumer. Returns `update(symbols)` and `release()` |
| `start()`, `stop()` | Listens to the connection, or stops and cancels the waiting frame |

Demand can be changed at any time, also before `start()`.
