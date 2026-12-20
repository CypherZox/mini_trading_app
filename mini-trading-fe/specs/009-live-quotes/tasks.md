# Tasks: Live Quotes

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

- [x] T001 [US1] Define consumer handles in `src/streaming/subscriptions/subscription-manager.ts`
- [x] T002 [US1] Test duplicate and overlapping demand
- [x] T003 [US1] Test visibility changes
- [x] T004 [US1] Test disconnect and restoration
- [x] T005 [US1] Test message size, refusals and release order
- [x] T006 [US1] Implement the subscription manager
- [x] T007 [US2] Create `test/fakes/manual-frames.ts`
- [x] T008 [US2] Test the newest quote per symbol in `src/streaming/quotes/quote-buffer.test.ts`
- [x] T009 [US2] Test older snapshots against waiting and stored quotes
- [x] T010 [US2] Test equal times and unchanged quotes
- [x] T011 [US2] Test one update per frame
- [x] T012 [US2] Implement `src/streaming/quotes/quote-buffer.ts`
- [x] T013 [US2] Test `src/stores/live-quotes/live-quotes-store.ts`
- [x] T014 [US2] Implement batch updates that keep unchanged objects
- [x] T015 [US3] Join everything in `src/streaming/quotes/live-quotes.ts`
- [x] T016 [US2] Implement the five hooks in `src/hooks/streaming/`
- [x] T017 [US2] Test render counts
- [x] T018 [US1] Test release, suspension and stop
- [x] T019 Share `isInteger` and check quote and watchlist times with it
- [x] T020 Run all gates

## Dependencies

T001–T005 → T006; T007–T011 → T012; T013 → T014; all → T015 → T016–T018 → T020.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| Baseline after merging `main` | Pass. 392 tests |
| Expected failures before implementation | Quote, subscription, store and hook modules missing; times with a fraction accepted |
| All gates | Pass. 37 suites, 447 tests; the full suite repeated three times more |
| Coverage of the new production files | 100% of lines |
| Deliberate faults in scratch copies | All 19 caught, in subscriptions, buffer, store and hooks |
| Not checked | Real prices from the running backend, and a device. Both first run in milestone 011 |
