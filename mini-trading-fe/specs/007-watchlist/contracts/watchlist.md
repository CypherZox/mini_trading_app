# Contract: Watchlist

## Hooks

| Hook | Returns |
|---|---|
| `useWatchlist()` | Query result with the confirmed `Watchlist` |
| `useWatchlistSymbols()` | Query result with the confirmed symbols in order |
| `useIsWatchlisted(symbol)` | `boolean`, including a waiting change; undefined until known |
| `useAddToWatchlist()` | Mutation. Call `mutate(symbol)` |
| `useRemoveFromWatchlist()` | Mutation. Call `mutate(symbol)` |
| `useWatchlistMutationState(symbol)` | `{ isPending, error }` of the symbol's latest change, from any component |

An error stays until the symbol's next change, or five minutes.

## After a change

| Outcome | Watchlist | Instruments |
|---|---|---|
| Success | Replaced by the response | Read again |
| `network`, `timeout`, `decoding`, HTTP 5xx | Read again | Read again |
| `watchlist_full` | Read again | Read again |
| Any other failure | Kept | Kept |
