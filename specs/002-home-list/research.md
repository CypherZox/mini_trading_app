# Feature 002: Research

Phase 0 for [`plan.md`](./plan.md). The draft plan's Technical Context had no open questions. These are the decisions the constitution check raised, plus one fact that was checked.

## R1: Sharing one upstream call when the cache expires

- **Decision:** a `sync.Mutex` in the repository, held while checking and refreshing the cache.
- **Rationale:** a request arriving during a refresh waits for the lock, then reads the fresh value, so concurrent misses cause one Alpaca call. The app has one user, so waiting requests are rare, and the client's 5-second timeout bounds the wait. This needs only the standard library, as principle VIII prefers.
- **Alternatives considered:**
  - `golang.org/x/sync/singleflight`: the same result without holding a lock across the call, but it makes `x/sync` a direct dependency for no real gain at this scale.
  - No coordination: two simultaneous misses would make two calls. That's harmless with the 200-a-minute limit, but the plan's test "concurrent calls share one upstream request" would have nothing to test.

## R2: Checking responses against the contract

- **Decision:** handler tests compare response bodies with JSON fixtures in `instruments/testdata/`. The fixtures cover a mixed list, an empty ranking (`mostActiveAsOf: null`) and the warning case. `contracts/instruments.openapi.yaml` stays as documentation for the client.
- **Rationale:** loading the OpenAPI file in tests needs a library such as `kin-openapi`, which the draft plan didn't list as a dependency. Fixtures catch the same mistakes for one endpoint: a renamed field, `null` instead of `[]`, or seconds instead of milliseconds.
- **Alternatives considered:** `kin-openapi` validation. It's worth reconsidering once there are several endpoints, or when the client generates types from the contract.

## R3: Whether the free plan includes the screener

- **Decision:** treat the screener as available; no fallback source is needed.
- **Rationale:** on 2026-12-17 at 17:34 UTC, the account's keys returned `GET /v1beta1/screener/stocks/most-actives?by=volume&top=40`, with `last_updated` matching the current session. The results included ETFs and leveraged funds (SOXL, TQQQ, IBIT) and low-priced stocks, which spec 002 accepts.
- **Alternatives considered:** none needed.

## R4: Watchlist order

- **Decision:** newest added first, as spec 002 says (`created_at` descending).
- **Note:** the earlier draft `backend-service/specs/001-most-active-quotes/spec.md` says oldest first, and also includes prices and a daily ranking. It is superseded by specs 001 (live quotes) and 002 (home list) in the repo-level `specs/` folder, and should be deleted to avoid confusion.
