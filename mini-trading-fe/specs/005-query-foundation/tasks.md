# Tasks: Query Foundation

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

- [x] T001 [US1] Test and create the key functions in `src/query/client/query-keys.ts`
- [x] T002 [US2] Write retry and delay tests in `src/query/client/retry-policy.test.ts`
- [x] T003 [US2] Implement `src/query/client/retry-policy.ts`
- [x] T004 [US1] Implement `src/query/client/create-query-client.ts` after its tests
- [x] T005 [US1] Create isolated test helpers in `test/helpers/query.tsx`
- [x] T006 [US1] Verify cancellation through the HTTP client in `test/integration/query-http.test.ts`
- [x] T007 [US1] Verify request sharing and cache reuse in `src/query/client/create-query-client.test.tsx`
- [x] T008 [US1] Test stale data and failed refetches
- [x] T009 [US1] Test clean-up and independent clients
- [x] T010 Run all gates

## Dependencies

T001, T002 → T003 → T004, T005 → T006–T009 → T010.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| Expected failures before implementation | Key, policy and client modules missing |
| All gates | Pass. Test Suites: 21 passed, 21 total. Tests:       217 passed, 217 total |
| REST state in Zustand | None: no store exists yet |
| Six deliberate faults in a scratch copy | All caught: a third retry, server delay ignored, 4xx retried, mutations retried, data always stale, wrong clean-up time |
