# Feature Specification: Instruments

**Feature Branch**: `006-instruments`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 006 of the frontend foundation plan: "As a future Markets screen consumer, I can retrieve the authoritative ordered instrument list and independently observe an individual instrument."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Read the instrument list (Priority: P1)

A consumer reads the backend's home list exactly as the backend built it.

**Why this priority**: It is the app's main list, and the backend alone decides what is in it.

**Independent Test**: Answer the endpoint with fake responses and compare the result.

**Acceptance Scenarios**:

1. **Given** 24 instruments, **Then** the same 24 are returned in the same order.
2. **Given** fewer instruments, or none, **Then** the shorter or empty list is a success and nothing is added.
3. **Given** a watchlist symbol outside the ranking, **Then** its ranking data is null.
4. **Given** the ranking is unavailable, **Then** the list is a success that carries `most_active_unavailable`.
5. **Given** the request fails, **Then** the error is exposed and the consumer can try again.

### User Story 2 - Observe one part of the list (Priority: P2)

A consumer observes only the ordered symbols, or only one instrument, and updates only when that part changes.

**Why this priority**: One row must not update because another row did.

**Independent Test**: Count renders while unrelated data changes.

**Acceptance Scenarios**:

1. **Given** several consumers of the list, its symbols and one instrument, **Then** one request is made.
2. **Given** one instrument's ranking changes, **Then** consumers of other instruments and of the symbols don't render again.
3. **Given** a symbol that isn't in the list, **Then** the result is null, which differs from data that hasn't loaded.

### Edge Cases

- An item that can't be read makes the whole response a decoding error. Leaving it out would silently hide one of the user's symbols.
- Ranking data is refused unless rank is an integer of at least 1, and volume and trade count are nonnegative integers. A ranking time is refused unless it is null or an integer. Zero counts and a null time are kept.
- A warning this version doesn't know is left out, so a newer backend doesn't break an installed app.
- A hook used outside its provider fails with a message that names the hook and the provider.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The list MUST keep the backend's order, length, sections, nullable ranking data, ranking time and known warnings.
- **FR-002**: The app MUST NOT rank, fill, merge or remove instruments, or request prices here.
- **FR-003**: Responses MUST be validated at runtime before they reach the cache.
- **FR-004**: All three hooks MUST read the single `['instruments']` cache entry.
- **FR-005**: Consumers of a selected part MUST NOT render when only other parts change.
- **FR-006**: Hooks MUST receive the API through a provider, not import an instance.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A list of 24 is returned unchanged.
- **SC-002**: Any number of mounted consumers cause one request.
- **SC-003**: An unrelated update causes zero extra renders.

## Assumptions

- The default freshness of 30 seconds from milestone 005 applies.
- `ApplicationProvider`, which supplies the API in the running app, arrives in milestone 011.
