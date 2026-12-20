# Feature Specification: Query Foundation

**Feature Branch**: `005-query-foundation`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 005 of the frontend foundation plan: "As a developer, I can add a REST feature by defining its endpoint adapter, query key, and query options without recreating cache management or error handling."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Share REST data in memory (Priority: P1)

Several consumers of the same data share one request and one in-memory result.

**Why this priority**: Every REST feature stores its data this way.

**Independent Test**: Use fake requests and an isolated client.

**Acceptance Scenarios**:

1. **Given** two consumers of one key, **When** both start, **Then** one request is made.
2. **Given** data less than 30 seconds old, **When** a new consumer starts, **Then** no request is made; after that, it is fetched again while the old data stays visible.
3. **Given** loaded data, **When** fetching it again fails, **Then** the data stays available beside the error.
4. **Given** the last consumer leaves during a request, **Then** the request is cancelled; **given** another consumer remains, **then** it isn't.
5. **Given** two clients, **Then** they share no data.

### User Story 2 - Retry only what can succeed (Priority: P1)

Temporary failures are retried at most twice, and others are shown at once.

**Why this priority**: Repeating an invalid request wastes time, and ignoring the server's delay makes an overload worse.

**Independent Test**: Check the decision for each failure, and the timing with a fake clock.

**Acceptance Scenarios**:

1. **Given** a network failure, timeout, 429 or 5xx, **Then** it is retried up to two times, after 1 and then 2 seconds.
2. **Given** a delay requested by the server, **Then** the retry waits exactly that long.
3. **Given** any other failure, **Then** there is no retry.
4. **Given** a failed write, **Then** there is no retry.

### Edge Cases

- An exception that isn't an application error is a programming mistake and isn't retried.
- A session failure reaches the query as its original error. A retry then starts a new session attempt, which never repeats a used refresh token (milestone 004).

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: REST data MUST live only in the Query cache, in memory.
- **FR-002**: Each application provider and each test MUST be able to create its own client.
- **FR-003**: Keys MUST come from shared functions that accept only normalized symbols, and MUST NOT contain credentials.
- **FR-004**: Data MUST be fresh for 30 seconds and kept for 5 minutes after its last use, by default. Both MUST be configurable.
- **FR-005**: There MUST be no polling.
- **FR-006**: Retries MUST follow the [policy](./contracts/query.md).
- **FR-007**: Hooks MUST return the library's own result, with no second loading or error model.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A failing request causes at most three calls.
- **SC-002**: A request with a server delay is never repeated early.
- **SC-003**: A permanent failure causes exactly one call.

## Assumptions

- The watchlist uses its own freshness of zero, set with its query in milestone 007.
- Refreshing when the app returns to the foreground needs app state, which is connected in milestone 011.
