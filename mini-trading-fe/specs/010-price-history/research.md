# Research: Price History

## R1. One Query entry per symbol and period

- **Decision**: an infinite query with the key `['bars', symbol, period]`. Windows are page parameters.
- **Rationale**: a new symbol or period is a new entry, so old bars can't appear under it.

## R2. Merging pages

- **Decision**: `select` with one module-level function, which uses `flattenBars`.
- **Rationale**: Query runs it only when the pages change, not on every render.

## R3. Calls while something is loading

- **Decision**: `loadOlder()` joins a running request instead of replacing it.
- **Rationale**: a chart can call it many times while scrolling. Query's default would cancel and
  restart the request each time.
- If the running request is a refresh, the older page isn't loaded. The chart's next call loads it.

## R4. Cost of a refresh

- Query refreshes every loaded page, one after another, so that the pages still join up. A chart with
  ten pages makes ten requests when it becomes old and the app returns to the foreground.
- Accepted for now. If it matters in use, the refresh can be limited to the newest page.

## R5. React Compiler in tests

- **Found**: the app is built with React Compiler, but tests weren't. `useWatchlistMutationState` read
  the clock while rendering. The compiler reused that result, so in the app the error never expired,
  although its test passed.
- **Decision**: keep the expiry in state, and build the code under test with the compiler too, through
  Jest's `transform` setting.
