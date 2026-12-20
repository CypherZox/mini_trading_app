# Implementation Plan: Project Foundation

**Branch**: `001-foundation` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

Make the quality checks trustworthy, block real network access in tests, and add an injectable,
validated environment factory.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: Expo SDK 58, React Native 0.88, React 19.3

**Storage**: N/A

**Testing**: Jest 30 with `jest-expo`, React Native Testing Library 14

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: no changes to existing screens or to `../specs`

## Constitution Check

| Principle | Status |
|---|---|
| I, VII, XI | Pass: one small factory, one setup file, no speculative test doubles |
| II, III | Pass: no business logic is introduced |
| IV, V | Pass: the factory takes values as a parameter and nothing is created at module scope |
| VI, VIII, IX | Not applicable yet |
| X | Pass: tests were written first |
| XII | Pass: the gates are established here |

## Project Structure

```text
.specify/                        Spec Kit workspace, constitution, tasks template override
eslint.config.js                 Expo rules, plus no `any`
tsconfig.json                    Strictness fix, Jest types, project boundary
package.json                     Lint script, Jest configuration
src/config/environment.ts        createEnvironment, EnvironmentError
src/config/environment.test.ts
test/setup/block-network.ts      Replaces the global fetch and WebSocket
test/harness.test.tsx            Proves the harness itself works
```

**Structure Decision**: unit tests sit beside the code and shared test infrastructure under `test/`.
Nothing but routes goes in `src/app`, because Expo Router treats every file there as a route.

Design details: [research.md](./research.md), [environment contract](./contracts/environment.md).
No `data-model.md` is needed for a single two-field entity.
