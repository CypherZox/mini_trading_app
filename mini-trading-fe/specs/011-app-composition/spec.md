# Feature Specification: App Composition

**Feature Branch**: `011-app-composition`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 011 of the frontend foundation plan: connect every service to the running app, through one provider.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Use the data layer from any screen (Priority: P1)

A screen calls a hook and gets data, without creating or configuring anything.

**Why this priority**: Nothing built so far runs in the app until this exists.

**Independent Test**: Render the hooks under the provider with a fake backend, socket and device.

**Acceptance Scenarios**:

1. **Given** a first launch, **Then** one guest sign-in serves every request and the one socket.
2. **Given** a saved session, **Then** it is used, and renewed once if it is old.
3. **Given** a hook outside the provider, **Then** the error names the hook and the provider.
4. **Given** the existing screen, **Then** it looks the same.

### User Story 2 - Nothing is left behind (Priority: P1)

Mounting, unmounting and mounting again leaves one set of services running, or none.

**Why this priority**: Leaks here are duplicate sockets, sign-ins and timers.

**Independent Test**: Mount under StrictMode, unmount, and count sockets, listeners and timers.

**Acceptance Scenarios**:

1. **Given** StrictMode, **Then** one socket stays open.
2. **Given** the provider unmounts, **Then** no socket, timer, frame or listener remains.
3. **Given** two providers, **Then** they share no data, session or connection.

### Edge Cases

- Missing or wrong environment variables stop the app at once, with an error naming them.
- Creating the services does nothing by itself, because React may create them twice, and the web server creates them to render a page.
- The web app keeps its session in memory only.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: One function MUST create every service, with all platform features passed to it.
- **FR-002**: Creating the services MUST NOT use the network, storage, timers or listeners.
- **FR-003**: Starting and stopping MUST be repeatable.
- **FR-004**: Values given to hooks MUST stay the same objects while mounted, and MUST NOT expose tokens.
- **FR-005**: Scenarios IT-001 to IT-018 of the plan MUST pass with the complete app and only the backend and device replaced.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A screen needs only the 16 hooks, and no other module.
- **SC-002**: After unmounting, the counts of open sockets, timers, frames and listeners are zero.

## Assumptions

- The backend address comes from `EXPO_PUBLIC_API_URL` and `EXPO_PUBLIC_WS_URL`. The second is the complete stream address.
- Screens stay out of scope.
