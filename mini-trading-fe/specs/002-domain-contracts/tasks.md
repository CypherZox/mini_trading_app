# Tasks: Backend Contracts and Domain

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [data-model.md](./data-model.md)

## Phase 1: User Story 1 - Rely on the backend's own contracts

- [x] T001 [US1] Configure REST generation in `scripts/generate-api.mjs` and `package.json`
- [x] T002 [US1] Generate the four modules in `src/api/generated/`
- [x] T003 [US1] Add drift verification as `npm run check:api`
- [x] T004 [US1] Create typed success and error fixtures in `test/fixtures/`, checked in `test/contracts/generated-types.test.ts`

## Phase 2: User Story 2 - Work with domain entities

- [x] T005 [US2] Define the entities and time units of `data-model.md` in `src/domain/`

## Phase 3: User Story 3 - Reuse tested calculations

- [x] T006 [P] [US3] Write `src/domain/symbols/normalize-symbol.test.ts`
- [x] T007 [P] [US3] Write `src/domain/quotes/calculate-price-change.test.ts`
- [x] T008 [P] [US3] Write `src/domain/quotes/select-latest-quote.test.ts`
- [x] T009 [P] [US3] Write `src/domain/history/get-previous-window.test.ts` and `flatten-bars.test.ts`
- [x] T010 [P] [US3] Write `src/domain/symbols/get-subscription-diff.test.ts`
- [x] T011 [US3] See the tests fail, then implement each function

## Phase 4: Verification

- [x] T012 Enforce the domain and generated-type boundaries in `eslint.config.js` and confirm that they catch violations
- [x] T013 Run all gates from a clean install

## Dependencies

T001 → T002 → T003, T004. T005 → T006–T010 → T011. T012 and T013 are last.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| Expected failures before T011 | All six functions missing |
| `npm ci` in a separate copy, then all gates | Pass: 10 suites, 61 tests |
| Generated twice | Identical checksums |
| Hand-edited output, missing output, changed contract | `check:api` fails and names the file |
| New period added to a copy of the contract, then regenerated | `typecheck` fails until the domain type matches |
| Framework, generated-type and relative imports, `Date`, `Math.random` in domain code | `lint` fails |
| Generated types or fixtures imported from `src/config/` | `lint` fails |
| Coverage of domain functions | 100% of statements and branches |
| `npx expo-doctor` | 20 of 20 checks pass |
