# Tasks: Price History

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

- [x] T000 Run tests with React Compiler and repair `useWatchlistMutationState`
- [x] T001 [US1] Define the two request modes in `src/api/history/history-api.ts`
- [x] T002 [US1] Test all six periods in `src/api/history/history-api.test.ts`
- [x] T003 [US1] Test the nullable period and fractional volume
- [x] T004 [US1] Implement `src/api/history/`
- [x] T005 [US2] Test the previous window in `src/hooks/history/use-price-history.test.tsx`
- [x] T006 [US2] Test moved windows
- [x] T007 [US2] Test empty pages and `hasMore`
- [x] T008 [US2] Implement `src/query/history/history-query-options.ts`
- [x] T009 [US2] Test simultaneous calls
- [x] T010 [US2] Test order and overlap
- [x] T011 [US2] Test recovery from a failed older page
- [x] T012 [US1] Test changes of symbol and period
- [x] T013 [US1] Implement `src/hooks/history/use-price-history.ts`
- [x] T014 Run all gates

## Dependencies

T000; T001–T003 → T004 → T005–T007, T009–T012 → T008, T013 → T014.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| `main` with React Compiler in tests | 447 of 448 passed. The expiry of watchlist errors failed; repaired in T000 |
| Expected failures before implementation | History modules missing |
| All gates | Pass, with React Compiler. 39 suites, 493 tests; the full suite repeated twice more |
| Coverage of the new production files | 100% of lines |
| Deliberate faults in scratch copies | 10 caught, including the old expiry code |
| One fault not caught | A new merge function on every render. React Compiler already reuses it, so the result is the same |
| Not checked | Real bars from the running backend, and a device. Both first run in milestone 011 |
