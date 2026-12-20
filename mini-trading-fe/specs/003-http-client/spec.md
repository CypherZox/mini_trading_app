# Feature Specification: Shared HTTP Client

**Feature Branch**: `003-http-client`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 003 of the frontend foundation plan: "As a consuming service, I can execute a backend request through one predictable interface without managing authorization headers, JSON parsing, timeouts, or transport errors."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Send a request and get a typed result (Priority: P1)

A service describes a request and receives a decoded result or one predictable kind of error.

**Why this priority**: Every REST feature is built on it.

**Independent Test**: Use a fake network function and a manual timer; no backend or authentication is needed.

**Acceptance Scenarios**:

1. **Given** a path, query and body, **When** the request is sent, **Then** the address and JSON body are encoded correctly, and undefined query values are left out.
2. **Given** an empty success response, **When** the caller expects no content, **Then** the request succeeds without parsing JSON.
3. **Given** malformed JSON, or content the decoder refuses, **When** the status is a success, **Then** a decoding error is raised that doesn't contain the response.
4. **Given** a backend error, **When** it is received, **Then** the error holds its status, code, message and request ID, including codes not known to the app.
5. **Given** `Retry-After: 3`, **Then** the error says 3000 ms, and the request isn't repeated.

### User Story 2 - Bound and cancel requests (Priority: P1)

A caller can cancel a request, and no request waits forever.

**Why this priority**: Screens close and networks stall; neither may leave work behind.

**Independent Test**: Advance the manual timer or cancel, then check the error and that no timer or listener remains.

**Acceptance Scenarios**:

1. **Given** no response after 10 seconds, **Then** a timeout error is raised and the network call is aborted. This includes a body that stalls after the headers.
2. **Given** a caller that cancels, **Then** a cancellation error, distinct from a timeout, is raised.
3. **Given** a request that was already cancelled, **Then** nothing is sent.
4. **Given** any outcome, **Then** its timer and listener are gone.

### User Story 3 - Call protected endpoints (Priority: P1)

A service calls a protected endpoint without handling tokens, and an expired token is recovered from once.

**Why this priority**: Every endpoint except sign-in and refresh is protected.

**Independent Test**: Use a fake token provider.

**Acceptance Scenarios**:

1. **Given** a token, **When** a request is sent, **Then** it carries the token.
2. **Given** `401 unauthorized`, **Then** the provider is told which token was refused, and the request is sent once more with the new one.
3. **Given** a second `401`, **Then** the error is surfaced, with no third attempt.
4. **Given** any other error, **Then** there is no renewal and no second attempt.
5. **Given** a caller that cancels while a token is being obtained, **Then** only that caller stops waiting; the shared renewal continues.

### Edge Cases

- An error page from a proxy, which isn't the backend's JSON, still gives an HTTP error with its status.
- A `Retry-After` that isn't a whole number of seconds is ignored.
- Tokens, authorization headers and credential bodies never appear in an error.
- A backend error message that echoes a credential keeps its status, code, request ID and retry delay, with the credential removed.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Every REST request MUST go through one transport.
- **FR-002**: Every failure MUST be one error type with a category, as described in the [contract](./contracts/http-client.md).
- **FR-003**: Requests MUST time out after a configurable period, 10 seconds by default.
- **FR-004**: Cancellation MUST cover waiting for authorization, the request and the repeated request.
- **FR-005**: A protected request MUST be repeated at most once, and only after `401 unauthorized`.
- **FR-006**: The transport MUST NOT retry.
- **FR-007**: The generic networking code MUST NOT know any endpoint.
- **FR-008**: Errors MUST NOT contain credentials or response bodies.

### Key Entities

- **Application error**: category, code, message and, when known, status, request ID, retry delay and cause.
- **Request**: method, path, query, body, cancellation signal and decoder.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Every documented backend error code is preserved in the resulting error.
- **SC-002**: A protected request causes at most two network calls.
- **SC-003**: After each outcome, zero timers and listeners remain.

## Assumptions

- General retries belong to milestone 005 and real authentication to milestone 004.
- Feature adapters encode symbols in paths and supply decoders.
- On web, the backend must expose `X-Request-ID` and `Retry-After` through CORS. Otherwise the
  request ID comes from the body, and the delay is unknown.
