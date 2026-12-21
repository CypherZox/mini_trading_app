# Contract: Price History

## `usePriceHistory(symbol, period, active = true)`

| Field | Meaning |
|---|---|
| `bars` | Oldest first, one per time. Undefined until loaded |
| `resolution` | The backend's choice. Undefined until loaded |
| `oldestFrom`, `isFetching` | Cursor in Unix seconds and fetch activity across all pages |
| `isLoading` | The first page is loading |
| `error` | The first load, or a later `refetch`, failed |
| `hasOlder` | True while the oldest loaded page reports `hasMore`. An empty window does not by itself end history. Stop only when that page reports `hasMore: false`. |
| `isLoadingOlder`, `olderError` | State of the latest older page |
| `loadOlder()` | Loads one older page. Coalesces repeated gestures, waits for any refresh and drops pending work on blur or selection change |
| `refetch()` | Loads every page again |

## Requests

| Page | Query parameters |
|---|---|
| First | `period` |
| Older | `resolution`, `before`. Use the oldest page’s `from` as the exclusive cursor |

A page that doesn't start before the one it follows raises `history_not_older`, kind `protocol`.
