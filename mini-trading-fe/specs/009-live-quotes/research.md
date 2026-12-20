# Research: Live Quotes

## R1. Demand settles before anything is sent

- **Decision**: changes in demand are compared once, in a microtask after the code that made them.
- **Rationale**: when one component leaves as another arrives, React runs the first one's clean-up and
  then the second one's setup. Reacting to each would unsubscribe, drop the price and subscribe again.
  It also joins many consumers into one message.

## R2. Refused symbols

- *Backend*: refused symbols in a subscribe don't affect the others, and unsubscribing an unknown symbol
  is ignored. Capacity is 30 units for all clients; a price costs 2.
- **Decision**: remember refused symbols, and ask again only after a reconnect or after this app releases
  a symbol that was accepted.
- **Rationale**: those are the only moments when the app knows that room may exist.
- The error stays during such a request, so a row doesn't flash between an error and loading.

## R3. One update per frame

- **Decision**: keep the newest quote per symbol in a buffer, and store them all in the next frame.
- **Rationale**: the backend sends up to 10 batches a second. A frame is also the soonest that a screen
  can change, so nothing visible is lost.
- A waiting frame is cancelled on disconnect. Frames don't run in the background, and the snapshot
  after a reconnect brings the prices back.

## R4. What counts as a change

- `sentAt` and `source` describe the delivery, not the price. A quote that differs only there is
  treated as unchanged and keeps the old object.

## R5. Whole numbers

- The contracts define times as integers. `isInteger` moved from the instruments decoder to
  `src/shared/validation`, and now also checks quote times and the watchlist's `addedAt`.
