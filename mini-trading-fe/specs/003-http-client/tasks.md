# Tasks: Shared HTTP Client

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

## Phase 1: Setup

- [x] T001 Define the transport and client interfaces in `src/api/http/` and `src/shared/scheduling/timeout.ts`
- [x] T002 Define the error model in `src/shared/errors/app-error.ts` and adopt it in `src/config/environment.ts`
- [x] T003 Create the fake fetch and manual timer in `test/fakes/` and helpers in `test/helpers/`

## Phase 2: User Story 1 - Send a request and get a typed result

- [x] T004 [US1] Test URL, query, method and body in `src/api/http/http-transport.test.ts`
- [x] T005 [US1] Test success, empty responses and malformed JSON
- [x] T006 [US1] Test every documented error

## Phase 3: User Story 2 - Bound and cancel requests

- [x] T007 [US2] Test timeout and cancellation separately
- [x] T008 [US2] See the tests fail, then implement `createHttpTransport`

## Phase 4: User Story 3 - Call protected endpoints

- [x] T009 [US3] Test authorization with a fake token provider in `src/api/http/api-client.test.ts`
- [x] T010 [US3] Test one-time recovery and repeated unauthorized responses
- [x] T011 [US3] See the tests fail, then implement `createApiClient`

## Phase 5: Verification

- [x] T012 Verify that `src/api/http/` has no endpoint knowledge, and run all gates

## Dependencies

T001–T003 → T004–T007 → T008 → T009, T010 → T011 → T012.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| Expected failures before T008 and T011 | Transport, client and error modules missing |
| All gates | Pass: 12 total suites, 121 total tests |
| Endpoint names in `src/api/http/` outside tests | None |
| Nine deliberate faults in a scratch copy | All caught: missing abort, leaked timer, leaked listener, rejected token not passed on, old token repeated, recovery from any 401, `Retry-After` left in seconds, `fetch` called as a method, work started after cancellation |
