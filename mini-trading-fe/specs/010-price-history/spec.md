# Feature Specification: Price History

**Feature Branch**: `010-price-history`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 010 of the frontend foundation plan: "As a future chart consumer, I can retrieve the history of a symbol for a selected period and load progressively older data without duplicating or losing bars."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See a period (Priority: P1)

A chart reads the bars of one symbol for a chosen period.

**Why this priority**: It is what a chart shows first.

**Independent Test**: Answer each period with fake data and compare the request and result.

**Acceptance Scenarios**:

1. **Given** any of the six periods, **Then** one request names only that period, and the backend's resolution is kept.
2. **Given** no bars, **Then** the empty history is a success.
3. **Given** a change of symbol or period, **Then** the old bars are never shown as the new ones, and the old request is cancelled.

### User Story 2 - Go further back (Priority: P1)

A chart loads older bars as the user scrolls back.

**Why this priority**: A period shows only the newest part of the history.

**Independent Test**: Load several pages and compare each request with the page before it.

**Acceptance Scenarios**:

1. **Given** a page from 1000 to 1600, **Then** the next request sends `before=1000` with the returned resolution.
2. **Given** the backend moved the window, **Then** the next request is calculated from the returned window.
3. **Given** overlapping pages, **Then** each time appears once, in order, with the newer page's version.
4. **Given** several calls at once, **Then** one request is made.
5. **Given** the oldest page reports `hasMore: false`, **Then** no older request is made.
6. **Given** an empty older window whose page still reports `hasMore: true`, **Then** `hasOlder` stays true and another older request can be made.
7. **Given** an older request fails, **Then** the loaded bars stay, the failure shows separately, and it can be tried again.

### Edge Cases

- An "older" page that isn't older is refused, so loading can't repeat forever.
- An empty window is a success. It ends history only when that page reports `hasMore: false`.
- `window_too_large` is shown as it is. The app doesn't change the window or resolution to avoid it.
- Crypto volume can be a fraction.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A request MUST be a period, an exclusive cursor with resolution, or an explicit window. The types MUST rule out a mixture.
- **FR-002**: Every returned field MUST be kept and validated.
- **FR-003**: Paging MUST use the oldest returned `from` as the exclusive `before` cursor. Only explicit windows use `from` and `to`.
- **FR-004**: At most one older request MUST run at a time. A background refresh queues one pending scroll for the active selection.
- **FR-005**: Pages MUST stay in the Query cache as received, and bars MUST be derived from them.
- **FR-006**: History MUST NOT depend on live prices or build bars.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: After any number of pages, no time appears twice and none is lost.
- **SC-002**: A failed older page removes no bars.

## Assumptions

- The default freshness of 30 seconds applies.
- Live candles and chart drawing stay out of scope.
