# Research: Shared HTTP Client

## R1. Timeout and cancellation

- **Decision**: one `AbortController` per request, raced against the request itself.
- **Rationale**: the race settles the caller even if a platform ignores an abort while reading the
  body. `AbortSignal.any()` and `AbortSignal.timeout()` aren't relied on, because React Native's
  engines don't all provide them. It also keeps timeout and cancellation apart: an aborted `fetch`
  reports both the same way.

## R2. No cause on network and decoding errors

- **Decision**: leave `cause` empty for both.
- **Rationale**: some `fetch` implementations quote an invalid header value in the error, which
  would be the token. JSON parse errors quote the text, which could be a token response.

## R3. Validation belongs to the caller

- **Decision**: each request supplies `decode`. Anything it throws becomes a decoding error.
- **Rationale**: types don't check data at runtime, and the transport must not know endpoints.

## R4. The rejected token is passed to renewal

- **Decision**: `renewAccessToken(rejectedToken)`.
- **Rationale**: when several requests fail together, a late one can report a token that has
  already been replaced. Refreshing again would waste a rotation.

## R5. `fetch` is called as a plain function

- **Decision**: take it out of the dependencies object before calling it.
- **Rationale**: browsers throw "Illegal invocation" when `fetch` runs as another object's method.

## R6. `EnvironmentError` becomes an `AppError`

- **Decision**: extend `AppError` with kind `configuration`.
- **Rationale**: milestone 001 deferred this until the shared model existed. Its behaviour is
  otherwise unchanged.

## R7. `Retry-After`

- **Decision**: support whole seconds only, as the backend sends.
- **Rationale**: the date form would need a clock and isn't in any contract.
