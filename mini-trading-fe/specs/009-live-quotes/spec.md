# Feature Specification: Live Quotes

**Feature Branch**: `009-live-quotes`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 009 of the frontend foundation plan: "As a future consumer, I can request prices for currently visible symbols and independently observe the latest price, loading, or failure for each symbol."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Ask for visible symbols only (Priority: P1)

Each consumer says which symbols it shows, and the app subscribes to all of them together.

**Why this priority**: The backend's capacity is small and shared.

**Independent Test**: Change demand from several consumers and read the messages sent.

**Acceptance Scenarios**:

1. **Given** two consumers want AAPL, **Then** one subscription is sent. **Given** one leaves, **Then** it stays. **Given** both leave, **Then** one unsubscribe is sent.
2. **Given** demand changes, **Then** only the difference is sent, removals first, with at most 30 symbols in a message.
3. **Given** a reconnect, **Then** only the symbols wanted at that moment are subscribed again.
4. **Given** a symbol is released and wanted again at the same moment, **Then** nothing is sent and its price stays.

### User Story 2 - See the latest price (Priority: P1)

A consumer sees the newest price of one symbol, without updating for any other symbol.

**Why this priority**: Prices can change many times a second, and rendering all of them would freeze the screen.

**Independent Test**: Deliver quotes, run frames by hand, and count store updates and renders.

**Acceptance Scenarios**:

1. **Given** 100 quotes for AAPL before the next frame, **Then** one is stored: the newest.
2. **Given** 24 symbols change before a frame, **Then** the store updates once.
3. **Given** an older quote or snapshot arrives late, **Then** the newer price stays.
4. **Given** AAPL changes, **Then** a consumer of MSFT doesn't render.
5. **Given** a quote that changes nothing, **Then** nothing renders.

### User Story 3 - Understand problems (Priority: P2)

A consumer can tell a symbol that failed from one that is loading, and from a connection problem.

**Why this priority**: A missing price needs an explanation.

**Independent Test**: Send each kind of failure and read the state.

**Acceptance Scenarios**:

1. **Given** a symbol is unavailable, invalid or over the limit, **Then** only that symbol has an error.
2. **Given** a later price, **Then** the error clears.
3. **Given** the connection or the market data source fails, **Then** prices stay and the problem shows separately.
4. **Given** symbols refused for the limit, **When** the app releases others, **Then** the refused ones are requested again once.

### Edge Cases

- Quotes for a symbol that was just released are ignored.
- Releasing twice, or updating after release, does nothing.
- Reading a price never subscribes to it.
- Symbols wanted before the connection is ready are subscribed when it is.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Demand MUST be explicit, per consumer, and limited to visible symbols by the caller.
- **FR-002**: Incoming quotes MUST NOT update the store directly. At most one update MUST happen per frame.
- **FR-003**: Only the newest quote per symbol, by `asOf`, MUST be kept. On equal times the later arrival MUST win.
- **FR-004**: Unchanged symbols MUST keep the same object.
- **FR-005**: A lost connection MUST NOT remove prices.
- **FR-006**: The store MUST hold only symbols that are wanted.
- **FR-007**: Refused symbols MUST NOT be requested again in a loop.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100 quotes in one frame cause one store update.
- **SC-002**: A change to one symbol causes no render for the others.
- **SC-003**: After release and stop, no frame, subscription or stored symbol remains.

## Assumptions

- Screens decide which symbols are visible. Milestone 011 supplies the providers and starts the service.
- Live candles stay out of scope.
