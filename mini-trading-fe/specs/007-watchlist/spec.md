# Feature Specification: Watchlist

**Feature Branch**: `007-watchlist`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 007 of the frontend foundation plan: "As a future consumer, I can load, add, and remove watchlist symbols while observing the pending, successful, and failed states of those operations."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Read the watchlist (Priority: P1)

A consumer reads the user's saved symbols as the backend returns them, newest first.

**Why this priority**: Every other part builds on the confirmed list.

**Independent Test**: Answer the read with fake data and compare the result.

**Acceptance Scenarios**:

1. **Given** saved symbols, **Then** they are returned in backend order with the time each was added.
2. **Given** none, **Then** the empty list is a success.
3. **Given** a failed read, **Then** the error is exposed.
4. **Given** a loaded list, **When** a new consumer starts, **Then** the old list shows while it is read again.

### User Story 2 - Add and remove symbols (Priority: P1)

A consumer adds or removes a symbol and sees the intended membership at once.

**Why this priority**: It is the only thing a user can change.

**Independent Test**: Hold the backend's answer and check the state before and after it.

**Acceptance Scenarios**:

1. **Given** a change is waiting, **Then** membership shows the intended result and the confirmed list is untouched.
2. **Given** it succeeds, **Then** the backend's list replaces the confirmed list, and instruments are read again.
3. **Given** it fails, **Then** membership returns to the confirmed value and the error is exposed for that symbol.
4. **Given** several changes, **Then** they are sent one at a time in order, and one failure doesn't affect the others.
5. **Given** an add and then a remove of one symbol, **Then** membership shows the latest intent.

### User Story 3 - Recover the true list (Priority: P2)

The list becomes correct again when the app can't know what the backend holds.

**Why this priority**: A lost answer must not leave the app showing the wrong list.

**Independent Test**: Fail a change in each way and check whether the list is read again.

**Acceptance Scenarios**:

1. **Given** the answer was lost or unreadable, or the backend failed, **Then** the watchlist and instruments are read again.
2. **Given** `watchlist_full`, **Then** they are read again, because the list differs from what the app showed.
3. **Given** a definite refusal, **Then** nothing is read again.
4. **Given** a read that started before a change finished, **Then** its older answer never replaces the newer list.

### Edge Cases

- Membership is undefined until the list has loaded, unless a change is waiting.
- A change continues after the component that started it unmounts.
- Adding a saved symbol or removing an absent one succeeds and returns the unchanged list.
- A symbol's error stays until that symbol's next change, or five minutes, even if the component that started the change is still mounted.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The confirmed list MUST only ever be a response from the backend. The app MUST NOT edit it.
- **FR-002**: Adding and removing MUST be separate operations. There MUST be no toggle.
- **FR-003**: Changes MUST run one at a time and MUST NOT be retried automatically.
- **FR-004**: Waiting membership MUST be derived from Query's own mutations, with no second store.
- **FR-005**: The app MUST NOT check the 24-symbol limit itself.
- **FR-006**: Nothing MUST be saved on the device.
- **FR-007**: A membership consumer MUST NOT render when only other symbols change.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Intended membership shows before the backend answers.
- **SC-002**: Each change is sent exactly once.
- **SC-003**: After any failure, the list matches the backend once it can be read.

## Assumptions

- The watchlist is always treated as stale, so each new consumer reads it again.
