# Contract: Query Foundation

## Keys: `queryKeys`

| Data | Key |
|---|---|
| `instruments()` | `['instruments']` |
| `watchlist()` | `['watchlist']` |
| `bars(symbol, period)` | `['bars', symbol, period]` |

## Retry policy: `shouldRetry`, `getRetryDelay`

| Failure | Retries | Delay |
|---|---|---|
| `network`, `timeout` | 2 | 1 s, 2 s |
| `http` 429, or 500 and above | 2 | The server's delay, otherwise 1 s, 2 s |
| Everything else | 0 | |
| Mutations | 0 | |

## `createQueryClient(options?)`

| Option | Default |
|---|---|
| `staleTimeMs` | 30 seconds |
| `gcTimeMs` | 5 minutes |
| `retryDelay` | `getRetryDelay` |

The error type of every query and mutation is `AppError`.
