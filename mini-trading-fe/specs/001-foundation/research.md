# Research: Project Foundation

## Baseline (2026-12-20, before this milestone)

| Check | Result |
|---|---|
| `npm run typecheck` | Passed, but `noUncheckedIndexedAccess` had no effect |
| `npm run lint` | Could not run: ESLint not installed or configured |
| `npm test` | Passed with zero tests |

The plan expected type checking to fail because of `example/`. That directory is gitignored and no
longer present. It is still excluded, because `reset-project` conventions may recreate it locally.

## Result

All three checks pass, with 18 tests. Evidence is in [tasks.md](./tasks.md).

## R1. `noUncheckedIndexedAccess` was misplaced

- **Decision**: move it into `compilerOptions`.
- **Rationale**: it was a top-level `tsconfig.json` key, which TypeScript silently ignores.
  `test/harness.test.tsx` now holds a `@ts-expect-error` that fails the type check if the option is
  ever lost.

## R2. Lint command

- **Decision**: `expo lint . --max-warnings 0`, with `eslint-config-expo/flat` and
  `@typescript-eslint/no-explicit-any` as an error.
- **Rationale**: without a path, `expo lint` checks only `src`, `app` and `components`, so `test/`
  would be skipped. Most rules in the Expo config are warnings, which don't fail a gate.
- **Note**: `expo install` chose ESLint 9. npm reports it as no longer supported upstream, but it
  is the version the SDK 58 tooling selects.

## R3. Jest configuration

- **Decision**: keep the `jest-expo` preset; add a setup file, ignore `example/`, and set
  `passWithNoTests: false`.
- **Rationale**: the preset already maps `paths` from `tsconfig.json`, so a second alias list would
  only drift. It also sets `passWithNoTests: true`, which makes an empty run look like success.
- **Note**: `@/assets/*` is listed before `@/*` in `tsconfig.json`. TypeScript picks the most specific
  alias, but Jest takes the first match.

## R4. Blocking the network

- **Decision**: replace the global `fetch` and `WebSocket` with functions that throw.
- **Rationale**: a probe showed both are real and working in the Jest environment.
  `XMLHttpRequest` and `EventSource` don't exist there. Services receive fakes by injection, so
  they never need the globals.
- **Alternative rejected**: a request-mocking library. It adds a second way to fake the network
  beside injection.

## R5. Configuration errors

- **Decision**: a dedicated `EnvironmentError` with a list of issues.
- **Rationale**: the shared error model arrives in milestone 003, which can map this error to its
  configuration category. Reporting every issue at once avoids fixing them one run at a time.

## R6. Spec Kit templates

- **Decision**: keep the stock templates and override only `tasks-template` in
  `.specify/templates/overrides/`.
- **Rationale**: the stock version calls tests optional, which contradicts principle X. An override
  survives Spec Kit upgrades.

## Backend changes since the plan was written

Commit `2abff75` changed facts that the plan relies on. None affects this milestone. The decisions
need the project owner's confirmation in the milestone shown.

| Plan | Backend now | Milestone |
|---|---|---|
| Logout isn't registered | `POST /v1/auth/logout` is registered | 004 |
| Upstream limit is 15 symbols | 30 subscription units shared by all clients: prices cost 2 per symbol, bars 3. `error.channel` names a refused bars channel | 008, 009 |
| The stream has no authoritative candles | Opt-in `bars` channel, specified in `006-live-bars` | 008, 010 |
| History resolutions start at `5Min` | `1Min` is also accepted, in explicit windows only | 002, 010 |
