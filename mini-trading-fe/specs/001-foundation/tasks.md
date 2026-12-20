# Tasks: Project Foundation

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [contracts/](./contracts/)

## Phase 1: Setup

- [x] T001 Initialize frontend Spec Kit configuration in `.specify/` and `.claude/skills/`
- [x] T002 Create the frontend constitution in `.specify/memory/constitution.md`
- [x] T003 Make tests mandatory in `.specify/templates/overrides/tasks-template.md`

## Phase 2: User Story 1 - Trust the quality checks (P1)

- [x] T004 [US1] Repair strictness and project boundaries in `tsconfig.json`
- [x] T005 [US1] Configure Expo ESLint in `eslint.config.js` and the lint script in `package.json`
- [x] T006 [US1] Configure Jest, its types and ignored paths in `package.json` and `tsconfig.json`

## Phase 3: User Story 3 - Fail clearly on bad configuration (P2)

- [x] T007 [US3] Write environment tests in `src/config/environment.test.ts` and see them fail
- [x] T008 [US3] Implement `createEnvironment` in `src/config/environment.ts`

## Phase 4: User Story 2 - Test services and hooks in isolation (P1)

- [x] T009 [US2] Write harness tests in `test/harness.test.tsx`, see the network ones fail, then add `test/setup/block-network.ts`

## Phase 5: Verification

- [x] T010 Record baseline and final quality results in `research.md` and below

## Dependencies

T001 → T002 → T003. T004–T006 come before T007–T009. T010 is last.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| Expected failures before T008 and T009 | Missing module; real `fetch` and `WebSocket` didn't throw |
| `npm ci` in a separate copy, then all three gates | Pass: 2 suites, 18 tests |
| Gates with a broken file in `example/` | Pass: the directory is ignored |
| `noUncheckedIndexedAccess` removed | `typecheck` fails |
| Explicit `any` added under `test/` | `lint` fails |
| Real `fetch` called in a test | `test` fails with the guard's message |
| All test files removed | `test` fails |
| `npx expo-doctor` | 20 of 20 checks pass |
