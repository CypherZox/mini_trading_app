# Research: Query Foundation

## R1. Every 5xx is transient

- **Decision**: retry any status from 500 up, not only 500 and 503.
- **Rationale**: the backend sends only those two, but a proxy in front of it can answer 502 or 504
  for the same kind of temporary failure.

## R2. Errors are typed as `AppError`

- **Decision**: register `AppError` as the library's default error type.
- **Rationale**: consumers can read `error.code` without a cast. The type is a promise, not a check,
  so adapters must keep raising only `AppError`. The retry policy still checks at runtime.

## R3. Online detection

- **Decision**: keep the library's defaults and add no network library.
- **Rationale**: on web the browser reports connectivity, and requests wait while offline. On iOS and
  Android the library assumes it is online, so an offline request fails, is retried twice and then
  shows a network error. That is correct, only less immediate.

## R4. Focus is shared

- The library's focus and online managers are global, not part of a client. The app lifecycle
  (milestone 008) connects app state to it, and milestone 011 starts that lifecycle. Retries also wait while the app is inactive.

## R5. Timing in tests

- The library schedules retries with the global timer and offers no per-client scheduler. Timing
  tests use Jest's fake timers; other tests pass `retryDelay: () => 0`.
- Test clients never schedule clean-up (`gcTimeMs: Infinity`), so no timer outlives a test.
