# Tasks: Guest Authentication and Secure Storage

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

## Phase 1: Adapters

- [x] T001 Create the auth adapter on generated types in `src/api/auth/auth-api.ts`
- [x] T002 Define the storage interface in `src/storage/credentials/credential-storage.ts`
- [x] T003 Implement in-memory storage and shared adapter tests in `src/storage/credentials/key-value-storage.test.ts`
- [x] T004 Implement native storage in `src/storage/credentials/secure-store-storage.ts`
- [x] T005 Use the in-memory storage as the web storage, `src/storage/credentials/memory-storage.ts`
- [x] T006 Test empty, corrupted and unknown records in `src/storage/credentials/credential-storage.test.ts`

## Phase 2: User Stories 1 to 3 - Session manager

- [x] T007 Define the private interface in `src/auth/session/session-manager.ts`
- [x] T008 [US1] Test sign-in and restoration in `src/auth/session/session-manager.test.ts`
- [x] T009 [US1] Test early renewal and recovery from a rejected token
- [x] T010 [US2] Test simultaneous sign-ins and refreshes
- [x] T011 [US3] Test rotation and ambiguous failures
- [x] T012 [US3] Test credential replacement and storage failures
- [x] T013 See the tests fail, then implement the session manager

## Phase 3: Integration

- [x] T014 Test the session with the HTTP client in `test/integration/session-http.test.ts`
- [x] T015 Verify that no token reaches the public state or an error
- [x] T016 Run all gates

## Dependencies

T001–T006 → T007 → T008–T012 → T013 → T014, T015 → T016.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| Expected failures before implementation | Auth, storage and session modules missing |
| All gates | Pass. Test Suites: 17 passed, 17 total. Tests:       182 passed, 182 total |
| Twenty simultaneous starts, and twenty rejections | One sign-in, and one refresh, also with the real HTTP client |
| Bug found in review | A listener asking for a token during `loading` started a second sign-in. Test added first, then fixed |
| Eight deliberate faults in a scratch copy | All caught: no shared operation, record not removed before refresh, token kept after an unknown outcome, rate limit ignored, late report refreshing again, new pair not saved, no renewal margin, no sign-in after a refusal |
| Real SecureStore on a device | Not tested. It is first used in milestone 011 |
