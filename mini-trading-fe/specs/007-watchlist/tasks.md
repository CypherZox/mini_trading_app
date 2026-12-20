# Tasks: Watchlist

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

- [x] T001 [US1] Reuse the contract fixtures in `test/fixtures/api-responses.ts`
- [x] T002 [US1] Test mapping and added times in `src/api/watchlist/watchlist-api.test.ts`
- [x] T003 [US1] Implement the list, add and remove operations in `src/api/watchlist/`
- [x] T004 [US1] Define `src/query/watchlist/watchlist-query-options.ts`
- [x] T005 [US1] Test initial, empty, successful and failed reads in `src/hooks/watchlist/watchlist-hooks.test.tsx`
- [x] T006 [US2] Test the add and remove changes
- [x] T007 [US2] Implement changes that run one at a time in `src/query/watchlist/watchlist-mutation-options.ts`
- [x] T008 [US2] Test waiting membership
- [x] T009 [US2] Test replacement by the complete response
- [x] T010 [US2] Test that instruments are read again
- [x] T011 [US3] Test simultaneous changes and older reads
- [x] T012 [US3] Test `watchlist_full` and lost answers
- [x] T013 [US2] Implement the six hooks in `src/hooks/watchlist/`
- [x] T014 Run all gates

## Dependencies

T001, T002 → T003 → T004; T005, T006, T008–T012 → T007, T013 → T014.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| Expected failures before implementation | API and hook modules missing |
| All gates | Pass. 25 suites, 287 tests; hook tests repeated five times |
| Coverage of the new production files | 100% |
| Deliberate faults in a scratch copy | All 11 caught: changes in parallel, older read kept, instruments not reloaded, answer not stored, full list not reloaded, reload after every failure, first change wins, any symbol's change counts, waiting change ignored, failed change still counts, list treated as fresh |
