# Feature Specification: Backend Contracts and Domain

**Feature Branch**: `002-domain-contracts`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 002 of the frontend foundation plan: "As a developer, I can consume backend-generated REST types while application logic operates on framework-independent entities."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Rely on the backend's own contracts (Priority: P1)

A developer uses REST types produced from the backend contracts and is told when they fall out of date.

**Why this priority**: Handwritten copies of a contract drift silently and fail at runtime.

**Independent Test**: Generate twice and compare; then change a contract or a generated file and see the drift check fail.

**Acceptance Scenarios**:

1. **Given** unchanged contracts, **When** types are generated again, **Then** the output is identical.
2. **Given** a changed contract, a hand-edited output or a missing output, **When** the drift check runs, **Then** it fails, names the file, and changes nothing.
3. **Given** a field that the contract allows to be null, **When** its type is used, **Then** null must be handled.

### User Story 2 - Work with domain entities (Priority: P1)

A developer writes application logic with entities that don't depend on the transport or on any framework.

**Why this priority**: Every later feature maps its responses into these entities.

**Independent Test**: The type check rejects mixed time units and unvalidated symbols; linting rejects a framework import in domain code.

**Acceptance Scenarios**:

1. **Given** a time in seconds, **When** it is used where milliseconds are expected, **Then** the type check fails.
2. **Given** unvalidated text, **When** it is used as a symbol, **Then** the type check fails.
3. **Given** domain code, **When** it imports a framework or generated type, or reads the clock, **Then** linting fails.

### User Story 3 - Reuse tested calculations (Priority: P1)

A developer calls one shared, tested function for each calculation that several features need.

**Why this priority**: Price movement, quote ordering and history paging must be the same everywhere.

**Independent Test**: Each function's tests run with no other part of the app.

**Acceptance Scenarios**:

1. **Given** `brk.b`, **When** it is normalized, **Then** the result is `BRK.B`; **given** only dots, non-ASCII letters, or more than 15 characters, **then** it is refused.
2. **Given** a price and the previous close, **When** movement is calculated, **Then** the absolute and percentage changes are returned unrounded.
3. **Given** no previous close, **Then** both changes are unavailable; **given** a previous close of zero, **then** only the percentage is.
4. **Given** a quote older than the current one, **Then** the current one is kept; **given** the same time, **then** the later arrival wins.
5. **Given** the window [1000, 1600), **When** the previous window is requested, **Then** it is [400, 1000) at the same resolution.
6. **Given** overlapping pages in any order, **When** they are flattened, **Then** bars are in time order, each time appears once, the later window's version wins, and the pages are unchanged.
7. **Given** current and wanted symbols, **When** they are compared, **Then** only the differences are returned.

### Edge Cases

- A lowercase `ß` or `ä` is refused before uppercasing, which could otherwise change it into other letters.
- A symbol followed by a line break is refused.
- No pages, and empty pages, flatten to no bars.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: REST types MUST be generated from the four backend contracts, without copying or changing those contracts.
- **FR-002**: Generated files MUST be deterministic, committed and checked for drift.
- **FR-003**: No handwritten duplicate of a REST type may exist.
- **FR-004**: Generated types MUST be usable only in transport code and test infrastructure.
- **FR-005**: Entities MUST keep every backend field, including those not displayed yet, and the meaning of null.
- **FR-006**: Times in seconds and in milliseconds MUST NOT be interchangeable.
- **FR-007**: Symbol rules MUST match the backend's shared symbol implementation.
- **FR-008**: The six shared calculations MUST be pure and tested in isolation.
- **FR-009**: Typed fixtures MUST exist for success and error responses.

### Key Entities

See [data-model.md](./data-model.md).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Two generations in a row give byte-identical files.
- **SC-002**: Any change to a contract's types is detected by one command.
- **SC-003**: Every valid and invalid symbol in the backend's own test gives the same result here.
- **SC-004**: Domain code has no framework, transport or clock dependency.

## Assumptions

- The live stream's contract is a different format. Its decoder belongs to milestone 008; only the quote entity is defined here.
- Live candles stay out of scope, so the stream's candle message has no entity.
- Mapping responses to entities belongs to the feature milestones.
- Rounding and formatting belong to future UI work.
