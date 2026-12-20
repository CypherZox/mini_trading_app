# Mini Trading Frontend Constitution

This document holds the lasting rules for `mini-trading-fe`, including future UI work. Backend
contracts live in [`specs/`](../../../specs/) at the repository root and are referenced, never
copied.

## Core Principles

### I. Single Responsibility

Every service, store, adapter and hook MUST have one clearly defined responsibility. A service that
needs another independent responsibility MUST delegate it to a separate dependency.

- The HTTP client executes requests; the session manager manages authentication; the token storage
  adapter persists credentials.
- The socket client manages the connection; the subscription manager manages symbol demand; the
  quote buffer batches prices; the quote store holds observable live-price state.
- An `AppService`, a `TradingManager`, or a store holding unrelated state MUST NOT be created.

**Why:** a unit with one job can be tested, replaced and understood alone.

### II. Pure Domain Logic

Domain code MUST be deterministic and independent of frameworks and infrastructure.

- Domain modules MUST NOT import React, React Native, Expo, TanStack Query, Zustand, networking
  clients, storage implementations or generated transport DTOs.
- Stateful services MUST receive time, randomness, network access and scheduling by injection.

**Why:** business rules can then be tested without a device, a clock or a server.

### III. Backend Authority

The backend owns business data and authoritative business decisions.

- The frontend MUST NOT reconstruct instrument ranking or ordering, watchlist capacity, most-active
  selection, market sessions, trading calendars, historical period boundaries or resolutions, quote
  availability, or authentication identity.
- It MAY derive values directly from supplied data, such as price change, percentage change or an
  older pagination window.
- A missing backend capability MUST be flagged before a frontend workaround is introduced.

**Why:** two implementations of one rule eventually disagree.

### IV. Explicit Dependency Injection

Services, stores and infrastructure adapters MUST be created by factory functions whose parameters
list every dependency.

- A service MUST NOT import a constructed instance, read another store implicitly, use a global
  container, create an infrastructure dependency internally, or read environment variables.
- Pure functions, types and immutable constants MAY be imported directly.
- Interfaces SHOULD be narrow, exposing only what the consumer needs.

**Why:** visible dependencies are replaceable dependencies.

### V. No Module-Level Instances

Mutable application instances MUST NOT be created at module scope. This covers API clients, query
clients, Zustand stores, sockets, storage wrappers, session managers, timers, and mutable maps and
buffers.

- Factories, pure functions, immutable constants and types are permitted.
- React Context declarations are permitted; providers MUST create their runtime values.

**Why:** module state outlives tests, Fast Refresh and web server requests, and leaks between them.

### VI. One Owner per State

| State | Owner |
|---|---|
| Instruments, watchlist, historical bars | TanStack Query |
| REST loading, errors, mutations, optimistic updates | TanStack Query |
| Live quotes and per-symbol streaming status | Zustand |
| Socket connection and upstream status | Zustand |
| Authentication credentials | Private auth module |
| Native credential persistence | SecureStore adapter |
| Web credentials | Private in-memory adapter |

- REST application data MUST NOT be copied into Zustand.
- Credentials MUST NOT enter the Query cache, Zustand, Context values exposed to consumers, or hook
  results.

**Why:** copies drift, and a credential that is never exposed can't leak.

### VII. Thin Data Adapters

The data layer MAY execute transport operations, serialize requests, decode and validate responses,
map DTOs to domain entities, and read and write storage. It MUST NOT own business decisions,
presentation formatting, screen state or navigation.

**Why:** transport changes stay separate from behaviour changes.

### VIII. Predictable Networking

- Every backend REST request MUST pass through the shared HTTP transport.
- Every error MUST be represented by one predictable error model.
- Authentication MUST be attached and renewed inside the network infrastructure.
- Retries MUST be bounded, and authentication recovery MUST be separate from general retries.

**Why:** consumers handle one set of outcomes, and failures can't turn into request storms.

### IX. Efficient Real-Time Updates

The live pricing pipeline MUST:

- maintain one authenticated socket per active application session;
- subscribe only to requested visible symbols, and release unused subscriptions;
- keep only the latest quote per symbol and reject older `asOf` values;
- publish quote updates at most once per animation frame;
- preserve object references for unchanged symbols and support individual symbol selectors;
- stop background socket activity.

An incoming quote MUST NOT directly trigger a React render or a Query cache write.

**Why:** rendering per message drops frames and drains the battery.

### X. Testability Before Integration

Every service MUST have a testable interface before it is integrated. For each service: define its
responsibility, then its dependencies and interface; create the test doubles; write failing
behavioural tests; implement the smallest solution; run the tests; integrate.

- Unit tests MUST NOT need a completed UI or a running backend.
- Production implementations MUST NOT silently substitute fake data.

**Why:** a test that was seen failing proves it can detect the fault.

### XI. Simplicity and Reuse

Use the smallest abstraction that fulfils the responsibility.

- Functions SHOULD be preferred over classes, and composition over inheritance.
- Duplicated logic MUST be extracted into shared pure functions or focused services.
- Generic repositories, base managers, needless wrapper layers, interfaces for already clear pure
  functions, and abstractions for hypothetical requirements MUST NOT be added.

**Why:** unused flexibility is still code to read.

### XII. Quality Gates

Every milestone MUST pass:

```bash
npm run typecheck
npm run lint
npm test -- --runInBand
```

Contract-related milestones MUST also pass the generated API drift check. A milestone is not
complete while any of its acceptance criteria is untested.

**Why:** a gate that is always green makes a new failure obvious.

## Technical Constraints

- TypeScript is strict, with `noUncheckedIndexedAccess`. `any` MUST NOT be used.
- The app supports iOS, Android and web. Expo APIs MUST be checked against the documentation of the
  installed SDK version.
- Dependencies are added with `npx expo install`; npm is the package manager.
- Backend contracts MUST be referenced from `../specs`. That directory MUST NOT be changed by
  frontend work.

## Development Workflow

1. Work on one milestone at a time, starting from its spec, plan and tasks.
2. Each plan MUST include a check against this constitution. An exception MUST be listed with its
   reason and the simpler option that was rejected.
3. Each change MUST be explained to the project owner: why it was made, and any React Native
   gotchas.
4. A change to specified behaviour MUST update the spec in the same change, including fixes made
   directly in code.
5. Each milestone stops for the project owner's review. Commits and pushes happen only after
   approval, on a branch for that milestone.

## Governance

- For how frontend code is written, this constitution takes priority over other project documents.
  Backend contracts are the authority on the API. If the two conflict, stop and resolve it with the
  project owner.
- Amendments need the project owner's approval and a version change: MAJOR for removing or
  redefining a principle, MINOR for adding one or materially expanding guidance, PATCH for wording.
- Every review MUST check compliance. Code that breaks a principle is fixed, or the exception is
  recorded in the feature's plan.

**Version**: 1.0.0 | **Ratified**: 2026-12-20 | **Last Amended**: 2026-12-20
