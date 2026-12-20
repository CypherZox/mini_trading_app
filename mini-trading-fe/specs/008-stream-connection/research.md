# Research: Stream Connection

Facts marked *backend* were read in `backend-service/services/trading/internal/prices`.

## R1. `ready` means the market data is live

- *Backend*: the state starts as `live`, and `status` follows `ready` only when it isn't.
- **Decision**: set `live` on `ready`, and let a following `status` correct it.

## R2. Renewing on an open socket

- *Backend*: a socket belongs to one user. Every guest sign-in returns the same user, so even a token
  from a new sign-in is accepted.
- **Decision**: the session announces each new token privately, and the manager sends it. Its renewal
  timer only asks the session for a usable token. Both paths therefore send through one function.
- If a renewal fails, nothing is tried again on that socket. The backend ends it at expiry, and the
  normal recovery connects with a new token.

## R3. Refused tokens

- **Decision**: renew and reconnect once, then stop with `error`. `ready` resets the count.
- **Rationale**: a token that was just issued and refused won't be accepted by asking again.
- Recovery uses the normal reconnect wait, so even a backend that accepts and then refuses can't cause
  a fast loop.

## R4. Reconnect waits

- **Decision**: 1, 2, 4, 8, 16, then 30 seconds, each multiplied by a random factor from 0.5 to 1.
- **Rationale**: without variation, every phone would return at the same moment after an outage.
- A longer wait requested by the backend while signing in is respected.

## R5. Platform sockets

- React Native and browsers both send `close` after `error`, so only `close` is handled.
- React Native throws when sending before `open`. The manager sends only after it.
- Both can deliver events after `close()` is called. Each handler checks that its socket is current.

## R6. App states

- iOS passes through `inactive` in both directions, and also for Control Center or a call. It is ignored.
- Android reports `background` whenever another activity is in front, including some system dialogs.
  The socket then closes and opens again, which costs about a second of live prices.
- On web, a hidden tab is `background`.
- **Decision**: react at once, without a delay. Timers may not run once the app is in the background.
- The work was planned for milestone 011. It moved here at review, and only starting it remains there.

## Known limitation

When a phone changes network, a socket can look open while nothing arrives. The backend sends no
heartbeat, and a quiet market looks the same, so the app can't tell them apart. The next token renewal,
at most 15 minutes later, or a return from the background fixes it. A regular heartbeat message from the
backend would allow a quick fix.
