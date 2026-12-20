# Tasks: Instruments

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

- [x] T000 Repair the integration tests that fail on `main`, and add `test/helpers/api-client.ts`
- [x] T001 [US1] Reuse the contract fixtures in `test/fixtures/api-responses.ts`
- [x] T002 [US1] Test complete, partial and empty lists in `src/api/instruments/instruments-api.test.ts`
- [x] T003 [US1] Test nullable metadata, warnings and invalid responses
- [x] T004 [US1] Implement `src/api/instruments/decode-instrument-list.ts`
- [x] T005 [US1] Implement `src/api/instruments/instruments-api.ts`
- [x] T006 [US1] Define `src/query/instruments/instruments-query-options.ts`
- [x] T007 [US1] Test loading, success, failure and retry in `src/hooks/instruments/instrument-hooks.test.tsx`
- [x] T008 [US2] Implement the context and the three hooks
- [x] T009 [US2] Verify that unrelated updates cause no render
- [x] T010 Run all gates

## Dependencies

T000–T003 → T004 → T005 → T006 → T007 → T008, T009 → T010.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| `main` before this milestone | Typecheck and five integration tests failed; repaired in T000 ([R4](./research.md)) |
| Expected failures before implementation | API module missing |
| All gates | Pass. 23 suites, 249 tests |
| Coverage of the new production files | 100% |
| Deliberate faults in a scratch copy | Eight caught: sorted by rank, list shortened, warnings dropped, cancellation not passed on, missing instrument reported as not loaded, value sharing off for the query, value sharing off for symbols, result object copied |
| One fault not caught | Value sharing off in `useInstrument` only. It changes nothing: the query already keeps unchanged items |
