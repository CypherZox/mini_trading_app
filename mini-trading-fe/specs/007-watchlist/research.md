# Research: Watchlist

## R1. Showing a change before it is confirmed

- **Decision**: leave the cached list alone and combine it with the waiting mutations when reading.
- **Rationale**: editing the cache would need an invented `addedAt` and a way to undo it. Here a failed
  change simply stops counting.

## R2. One change at a time

- **Decision**: both mutations share the `scope` id `watchlist`.
- **Rationale**: each answer holds the whole list, so answers arriving out of order would bring back an
  old one. Query starts a change only after the previous one and its success handler have finished.

## R3. Older reads

- **Decision**: cancel watchlist reads before storing a change's answer.
- **Rationale**: a read can start before the change is saved and answer after it.

## R4. When to read again after a failure

- **Decision**: only when the saved list may differ from the cached one ([contract](./contracts/watchlist.md)).
- **Limit**: after a timeout the backend may save the change later than that read. The next read
  corrects it, and every new consumer causes one.

## R5. Handlers live on the mutation

- Handlers passed to `mutate()` don't run if the component has unmounted. Those in the mutation's
  options do, so all cache work is there.

## R6. Changes while the app is in the background

- Query holds only retries in the background, and changes have none. A waiting change is still sent as
  soon as the one before it finishes. (Corrected in milestone 008: this note said that it waits.)
