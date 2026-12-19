
# Mini Trading Backend Constitution

This document holds the lasting rules for `backend-service`. Contracts, endpoints and data models
live in the architecture spec, [`specs/00-architecture.md`](../../../specs/00-architecture.md).

## Core Principles

### I. Layered Design

Every feature MUST follow handler → service → repository. Consumers are entry points at the same
level as handlers and call the same services.

- Handlers and consumers MUST only decode, validate shape, call a service and encode the result.
- Services MUST hold all business rules, and MUST NOT reference HTTP, SQL or provider types.
- Repositories MUST only read, write and map data. They MUST NOT contain business rules.
- A layer MUST NOT skip the one below it or call the one above it.

**Why:** a new entry point, such as a Kafka consumer, can be added without touching business logic.

### II. Interfaces and Dependency Injection

- Each layer MUST expose an interface `X`, a private struct, and a constructor `NewX(deps...) X`.
- Dependencies MUST be wired with Uber Fx. Each feature MUST expose one `Module`.
- Package-level mutable state and `init()` side effects MUST NOT be used.
- Mocks MUST be generated with `mockgen`, never written or edited by hand.

**Why:** dependencies stay visible and replaceable, and wiring errors stop the service at startup.

### III. Explicit Boundaries

- The client MUST reach market data only through this service.
- Calls to another service or provider MUST go through a client in `sdk/`.
- Provider types, symbols and quirks MUST NOT appear outside `sdk/` and the repository or consumer
  that uses them.
- `pkg/` MUST NOT import from `services/`.

**Why:** changing provider, or splitting out a service, stays a local change.

### IV. Focused Testing

- Tests MUST cover complex logic, consumers and handlers.
- Tests MUST NOT be added for simple pass-through code, wiring or getters.
- Time-dependent tests MUST use fake time, not real waiting.
- Tests MUST NOT call Alpaca or any other live provider.

**Why:** effort goes where bugs are likely. This rule takes priority over any template that asks for
tests on every task.

### V. Security and User Data

- Secrets MUST come from the environment. They MUST NOT be committed, logged or sent to a client.
- Every route MUST require a user token, except health checks and guest sign-in.
- Every unauthenticated route that writes data MUST be rate limited.
- User data MUST be scoped by the user ID from the verified token, never by one in the request.
- `X-Forwarded-For` MUST be ignored unless the peer is a configured trusted proxy.

**Why:** guests have no password, so the token is the only thing separating one user from another.

### VI. Traceability

- Every request MUST pass through the shared request ID, logging and panic recovery middleware.
- Route-specific concerns MUST be composed with `middleware.Chain`, not written inside handlers.
- Logs MUST be structured with Zap, and MUST NOT contain tokens, headers or query strings.
- Errors sent to clients MUST use the shared error shape and MUST NOT expose internal details.
- Individual price ticks MUST NOT create a log line or trace span. Report periodic totals instead.

**Why:** one request can be followed from the app to the provider without drowning in tick noise.

### VII. Resilient Live Data

- Reading the provider stream MUST NOT wait on sending to clients.
- A slow client MUST miss intermediate prices rather than build up an unbounded backlog.
- Ticks older than the latest one for their symbol MUST be dropped.
- Reconnects MUST use exponential backoff with jitter, then restore subscriptions.
- Clients MUST be told when prices are stale or the provider is disconnected.
- Every goroutine MUST have an owner that stops it at shutdown.

**Why:** an old price shown as live is worse than no price.

### VIII. Simplicity

- Build only what the current spec needs. Leave a clear place for future work, not an unused
  implementation of it.
- The standard library MUST be preferred unless a dependency removes meaningful work.
- A new dependency MUST be justified in the feature's plan.

**Why:** the code should be easy for another engineer to read and extend.

## Technology Constraints

| Area | Choice |
|---|---|
| Language | Go, at the version in `go.mod` |
| HTTP | `net/http` and its router |
| Dependency injection | Uber Fx |
| Logging | Zap |
| Mocks | `go.uber.org/mock` (`mockgen`) |
| Database | PostgreSQL, changed only through versioned up and down migrations |
| Market data | Alpaca, free plan |

- Only users and their watchlists are stored in PostgreSQL. Alpaca watchlists MUST NOT be used, as
  they belong to one shared account.
- The service runs as a single replica until price ingestion is split out, because Alpaca limits
  stream connections per user.

## Development Workflow

1. Work on one milestone at a time, starting from a reviewed spec.
2. Each plan MUST include a check against this constitution. Any exception MUST be listed with its
   reason and the simpler option that was rejected.
3. A contract change MUST update the architecture spec in the same change.
4. Before review, code MUST be formatted with `gofmt` and pass `make vet`, `make build` and
   `make test`.
5. Each change MUST be explained to the project owner on its own terms: why it was made, the idea
   behind it, and any effect on the React Native client.
6. Commits and pushes happen only with the project owner's approval.

## Governance

- For how code is written, this constitution takes priority over other project documents. The
  architecture spec is the authority on contracts. If the two conflict, stop and resolve it with
  the project owner.
- Amendments need the project owner's approval and a version change: MAJOR for removing or
  redefining a principle, MINOR for adding one or materially expanding guidance, PATCH for wording.
- Every review MUST check compliance. Code that breaks a principle is fixed, or the exception is
  recorded in the feature's plan.

**Version**: 1.0.1 | **Ratified**: 2026-12-17 | **Last Amended**: 2026-12-18
