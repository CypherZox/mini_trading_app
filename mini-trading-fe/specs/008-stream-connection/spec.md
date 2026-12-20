# Feature Specification: Authenticated Stream Connection

**Feature Branch**: `008-stream-connection`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 008 of the frontend foundation plan: "As an authenticated application session, I maintain one live socket that authenticates correctly, renews credentials, recovers from connection failures, and releases resources in the background."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Connect and stay signed in (Priority: P1)

The app opens one socket, signs in on it, and keeps it signed in.

**Why this priority**: No live price can arrive without it.

**Independent Test**: Play the backend with a fake socket and a manual clock.

**Acceptance Scenarios**:

1. **Given** a start, **Then** one socket opens, and its first message is `auth` with a usable token.
2. **Given** the backend hasn't said `ready`, **Then** nothing else can be sent.
3. **Given** the token nears its expiry, **Then** it is renewed and sent on the same socket, with no second `ready` expected.
4. **Given** a REST request renews the token first, **Then** the open socket receives the new token at once.

### User Story 2 - Recover from failures (Priority: P1)

The app reconnects by itself, without overloading the backend.

**Why this priority**: Mobile connections drop often.

**Independent Test**: Close, stall or refuse the fake socket, and advance the clock.

**Acceptance Scenarios**:

1. **Given** an unexpected close, **Then** exactly one reconnect is scheduled.
2. **Given** repeated failures, **Then** the waits grow from 1 to at most 30 seconds, with random variation, and start over after a success.
3. **Given** the token is refused, **Then** it is renewed before the next attempt. A second refusal in a row stops with an error.
4. **Given** no `ready` within 10 seconds of opening, **Then** the attempt counts as failed.
5. **Given** events from a replaced socket, **Then** they have no effect.

### User Story 3 - Stop in the background (Priority: P2)

The app uses no socket or timer while it is in the background.

**Why this priority**: The system suspends background apps, and an open socket wastes battery.

**Independent Test**: Suspend and resume in every state, and count sockets and timers.

**Acceptance Scenarios**:

1. **Given** any running state, **When** suspended, **Then** the socket closes and no timer is left.
2. **Given** a suspended connection, **When** resumed, even twice, **Then** one new socket opens.
3. **Given** a stop, **Then** everything is released, and a later start works.
4. **Given** the app goes to the background, **Then** the connection suspends and Query holds its retries. **Given** it returns, **Then** one socket opens, old data is read again and held retries continue.
5. **Given** a short interruption on iOS, such as Control Center, **Then** nothing is closed.
6. **Given** a launch in the background, **Then** nothing connects until the app is in the foreground.

### Edge Cases

- The market data source being down isn't a connection failure: the socket stays open.
- A message that can't be read is reported without its content, and the socket stays open.
- A message type this version doesn't know is ignored.
- Suspending or stopping while a token is being fetched opens no socket.
- The token is replaced while the socket is opening: only the newest one is sent.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: At most one socket and one reconnect timer MUST exist.
- **FR-002**: Tokens MUST come from the shared session, so REST and the socket never renew twice.
- **FR-003**: Tokens MUST NOT appear in the URL, headers, connection state or errors.
- **FR-004**: Incoming messages MUST be validated before use.
- **FR-005**: The app's connection and the backend's market data state MUST be separate.
- **FR-006**: The connection state MUST hold no socket, timer, token or retry logic.
- **FR-007**: Time, randomness and sockets MUST be injected.
- **FR-008**: Creating the manager or the lifecycle MUST have no effect until it is started.
- **FR-009**: One lifecycle MUST tell both the connection and Query when the app leaves and returns.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Simultaneous renewal needs from REST and the socket cause one refresh.
- **SC-002**: After suspending or stopping, no socket or timer remains.
- **SC-003**: No wait between attempts exceeds 30 seconds unless the backend asks for longer.

## Assumptions

- Subscriptions and prices arrive in milestone 009. Milestone 011 starts the lifecycle from the provider.
- Live candles stay out of scope, so a `bars` message counts as an unknown type.
