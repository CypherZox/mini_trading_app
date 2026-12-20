# Tasks: App Composition

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

- [x] T001 [US1] Test and add `src/runtime/platform.ts` and the platform storage
- [x] T002 [US1] Write IT-001 to IT-016 in `test/integration/application.test.tsx`
- [x] T003 [US2] Write IT-017 and IT-018 in `src/providers/application-provider.test.tsx`
- [x] T004 [US1] Implement `src/runtime/create-app-runtime.ts` and `create-device-runtime.ts`
- [x] T005 [US1] Implement `src/providers/application-provider.tsx` and `useSessionStatus`
- [x] T006 [US1] Use the provider in `src/app/_layout.tsx`
- [x] T007 [US1] Run against the real backend, a simulator, and real builds
- [x] T008 Write `docs/data-layer.md`
- [x] T009 Run all gates

## Dependencies

T001–T003 → T004 → T005 → T006 → T007–T009.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| Expected failures before implementation | Modules missing |
| All gates | Pass. 43 suites, 522 tests |
| Deliberate faults in scratch copies | 12 of 12 caught. One needed a stronger test first |
| iOS and web builds | Addresses built in. SecureStore only in the iOS build |
| Complete services on the real backend, from Node | 24 instruments, a live AAPL price, all six periods with older pages, a watchlist change (undone) |
| iPhone 17 Pro simulator, Expo Go, real backend | One sign-in; the socket closed in the background and opened again; a restart reused the saved session |
| Not checked | Android, a physical phone, and data hooks inside a real screen, because no screen uses them yet |
