# Feature Specification: Project Foundation

**Feature Branch**: `001-foundation`

**Created**: 2026-12-20

**Status**: In review

**Input**: Milestone 001 of the frontend foundation plan: "As a developer, I can create and test a service without requiring React Native rendering, real network access, or a running application."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Trust the quality checks (Priority: P1)

A developer installs the project and runs the type, lint and test checks. A pass means the code was really checked.

**Why this priority**: Every later milestone is accepted on the strength of these checks.

**Independent Test**: From a clean install, run the three checks, then introduce one fault of each kind and see the matching check fail.

**Acceptance Scenarios**:

1. **Given** a clean install, **When** the three checks run, **Then** all pass.
2. **Given** code that uses an array element without allowing for its absence, **When** types are checked, **Then** the check fails.
3. **Given** an explicit `any`, or any lint warning, in source or test code, **When** linting runs, **Then** the check fails.
4. **Given** a starter `example/` directory, **When** the checks run, **Then** it is ignored and left untouched.

### User Story 2 - Test services and hooks in isolation (Priority: P1)

A developer tests plain logic, a service with substituted dependencies, or a hook inside a provider, without rendering a screen or reaching a server.

**Why this priority**: The constitution requires every service to be tested before integration.

**Independent Test**: Run one test of each kind with no backend running.

**Acceptance Scenarios**:

1. **Given** plain logic, **When** its test runs, **Then** nothing is rendered.
2. **Given** a hook that reads from a provider, **When** it is tested with a wrapper, **Then** it returns the supplied value and reacts to updates.
3. **Given** a test that tries to use the real network, **When** it runs, **Then** the attempt fails with a message saying to inject a fake, and nothing is sent.

### User Story 3 - Fail clearly on bad configuration (Priority: P2)

A developer with a missing or wrong backend address learns which setting is wrong and why, before any request is made.

**Why this priority**: A bad address otherwise shows up later as a confusing network failure.

**Independent Test**: Supply valid and invalid values directly and compare the results, without setting real environment variables.

**Acceptance Scenarios**:

1. **Given** two valid addresses, **When** configuration is created, **Then** it holds both and can't be modified.
2. **Given** a missing or blank value, an unparseable address, or the wrong protocol, **When** configuration is created, **Then** it fails, naming the setting and the reason.
3. **Given** both values are wrong, **When** configuration is created, **Then** both problems are reported together.

### Edge Cases

- Whitespace around a value is ignored; a value of only whitespace is missing.
- `localhost:8080` without a protocol is reported as a protocol problem.
- A rejected value is not repeated in the error, in case a secret was pasted there.

## Requirements *(mandatory)*

### Functional Requirements

- **FE-001**: The frontend MUST have its own Spec Kit configuration.
- **FE-002**: Type checking MUST be strict, including for absent array and map elements.
- **FE-003**: Linting and testing MUST work from a clean installation.
- **FE-004**: Tests MUST support plain logic and hooks.
- **FE-005**: Application configuration MUST be validated and injectable.
- **FE-006**: Tests MUST NOT be able to call the real backend by accident.

### Key Entities

- **Environment**: the validated addresses of the REST API and the live stream.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: All three quality checks pass from a clean install.
- **SC-002**: Each deliberately introduced fault (unsafe element access, explicit `any`, real network call) is caught.
- **SC-003**: Every invalid configuration case produces an error naming the setting and the reason.

## Assumptions

- The stream address is the complete endpoint, including its path.
- Reading the real environment values belongs to the composition root (milestone 011).
- Other test doubles (clock, frame scheduler, fake fetch, fake socket and so on) arrive with the first milestone that needs them.
- Existing screens are unchanged.
