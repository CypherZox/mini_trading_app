# Contract: Price History

## `usePriceHistory(symbol, period)`

| Field | Meaning |
|---|---|
| `bars` | Oldest first, one per time. Undefined until loaded |
| `resolution` | The backend's choice. Undefined until loaded |
| `isLoading` | The first page is loading |
| `error` | The first load, or a later `refetch`, failed |
| `hasOlder` | True while the oldest loaded page reports `hasMore`. An empty window does not by itself end history. Stop only when that page reports `hasMore: false`. |
| `isLoadingOlder`, `olderError` | State of the latest older page |
| `loadOlder()` | Loads one older page. Does nothing when there is none or a request is running |
| `refetch()` | Loads every page again |

## Requests

| Page | Query parameters |
|---|---|
| First | `period` |
| Older | `resolution`, `from`, `to`. `to` is the `from` of the page before it |

A page that doesn't start before the one it follows raises `history_not_older`, kind `protocol`.
