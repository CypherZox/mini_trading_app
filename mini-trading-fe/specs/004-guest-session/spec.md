# Feature Specification: Guest Authentication and Secure Storage

**Feature Branch**: `004-guest-session`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 004 of the frontend foundation plan: "As a guest user, I can start the application and remain authenticated without seeing a login screen or losing my session because several requests attempted to refresh simultaneously."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Start without a login screen (Priority: P1)

The app signs in as a guest on first use and restores the saved session afterwards.

**Why this priority**: Every protected feature needs a session.

**Independent Test**: Start with empty, valid, expired and corrupted saved records, and count the sign-in and refresh calls.

**Acceptance Scenarios**:

1. **Given** no saved session, **When** the app starts, **Then** it signs in once and saves the session.
2. **Given** a saved session with a usable access token, **Then** no network call is made.
3. **Given** a saved session whose access token is expired or within 30 seconds of it, **Then** it is refreshed once.
4. **Given** an expired refresh token, or a corrupted or unknown record, **Then** the app signs in.

### User Story 2 - Renew once for everyone (Priority: P1)

Any number of callers that need a token at the same time cause one renewal.

**Why this priority**: The backend treats a second use of a refresh token as theft and revokes the session.

**Independent Test**: Make twenty simultaneous calls of each kind and count the backend calls.

**Acceptance Scenarios**:

1. **Given** twenty callers at startup, **Then** there is one sign-in.
2. **Given** twenty callers reporting the same rejected token, **Then** there is one refresh, and all get the new token.
3. **Given** a late report of a token that was already replaced, **Then** the current token is returned with no refresh.

### User Story 3 - Recover from failures safely (Priority: P1)

A failure never reuses a consumed refresh token, never loops, and always leaves a way to continue.

**Why this priority**: A lost response is common on mobile networks.

**Independent Test**: Fail each step and check the calls made, the saved record, the state, and the next attempt.

**Acceptance Scenarios**:

1. **Given** the backend refuses the refresh token, **Then** the app signs in, once, in the same operation.
2. **Given** a refresh whose outcome is unknown, **Then** the error is surfaced, and the next attempt signs in instead of refreshing.
3. **Given** the app is killed during a refresh, **Then** the next start finds no refresh token to reuse.
4. **Given** a rate limit, **Then** no call is made until the requested delay has passed. A rate-limited refresh token was not used, so it is kept.
5. **Given** a storage failure, **Then** it is surfaced, and the next attempt can still reach a working session.

### Edge Cases

- A renewal in the background keeps the state at `success`; only a missing session shows `loading`.
- A write failure after sign-in is surfaced once. The session then works from memory until the app restarts.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Sign-in MUST need no user action.
- **FR-002**: Native platforms MUST keep credentials in encrypted device storage; web MUST keep them in memory only.
- **FR-003**: The credentials MUST be saved as one versioned record.
- **FR-004**: Expiry MUST come from the backend's timestamps. Tokens MUST NOT be decoded.
- **FR-005**: At most one sign-in or refresh operation MUST be in progress.
- **FR-006**: The saved refresh token MUST be removed before it is sent.
- **FR-007**: The session MUST NOT retry on its own.
- **FR-008**: The public state MUST be `idle`, `loading`, `success` or `error`, and MUST NOT contain credentials or expiry times.

### Key Entities

- **Credentials**: access token, refresh token, and the expiry of each in milliseconds. Private.
- **Session status**: the public state, with an application error when it is `error`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Twenty simultaneous starts cause one sign-in.
- **SC-002**: Twenty simultaneous rejections of one token cause one refresh.
- **SC-003**: In every failure scenario, no refresh token is sent twice, except one that was refused by a rate limit.

## Assumptions

- The backend returns the same guest on every sign-in, so signing in again loses nothing.
- Logout is available in the backend but remains out of scope.
- Choosing the storage for each platform and exposing a hook belong to milestone 011.
- Notifying the socket of a renewed token belongs to milestone 008.
