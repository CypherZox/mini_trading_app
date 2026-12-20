# Tasks: Stream Connection

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

- [x] T001 [US1] Define the socket interface in `src/streaming/connection/socket-transport.ts`
- [x] T002 [US1] Create `test/fakes/fake-sockets.ts`
- [x] T003 [US1] Test and implement the codec in `src/streaming/protocol/`
- [x] T004 [US1] Test the first connection and first message
- [x] T005 [US2] Test the time limit for `ready`
- [x] T006 [US1] Implement `src/streaming/connection/connection-manager.ts`
- [x] T007 [US1] Test renewal on an open socket
- [x] T008 [US1] Add access grants to the session, and test shared renewal in `test/integration/session-stream.test.ts`
- [x] T009 [US2] Test and implement `src/streaming/connection/reconnect-delay.ts`
- [x] T010 [US2] Test events from replaced sockets
- [x] T011 [US1] Implement `src/stores/connection/connection-store.ts`
- [x] T012 [US3] Test suspend, resume and stop
- [x] T013 [US2] Test error and market data states
- [x] T014 Run all gates
- [x] T015 [US3] Test and implement `src/runtime/lifecycle/app-lifecycle.ts`, added at review

## Dependencies

T001, T002, T003, T009, T011 → T004, T005, T007, T008, T010, T012, T013 → T006 → T014.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| Expected failures before implementation | Stream and store modules missing, and session grants missing |
| All gates | Pass. 31 suites, 384 tests; the full suite repeated several times |
| Coverage of the new production files | 100% of lines |
| Deliberate faults in scratch copies | All 24 caught, including events from old sockets, kept timers, endless refusals, early messages, unannounced renewals and eight in the app lifecycle |
| Repaired | An instruments test from milestone 006 that sometimes counted renders too early |
| Not checked | A real socket against the running backend, and real app states on a device. Both first run in milestone 011 |
