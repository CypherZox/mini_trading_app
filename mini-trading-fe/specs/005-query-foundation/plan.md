# Implementation Plan: Query Foundation

**Branch**: `005-query-foundation` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

Key functions, a pure retry policy and a client factory on TanStack Query, with isolated test clients.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: `@tanstack/react-query` 5.108 (already installed)

**Storage**: memory only

**Testing**: Jest 30 with the real library, React Native Testing Library 14

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: no polling, no persistence, no Zustand

## Constitution Check

| Principle | Status |
|---|---|
| I, XI | Pass: three small modules; the library's result is used as it is |
| II, III | Pass: the retry policy is pure; no business decisions |
| IV, V | Pass: the client is made by a factory; nothing is created at module scope |
| VI | Pass: establishes Query as the only owner of REST data |
| VII | Not applicable |
| VIII | Pass: retries are bounded and separate from authentication recovery |
| IX | Not applicable |
| X, XII | Pass: tests first |

## Project Structure

```text
src/query/client/query-keys.ts            queryKeys
src/query/client/retry-policy.ts          shouldRetry, getRetryDelay
src/query/client/create-query-client.ts   createQueryClient
test/helpers/query.tsx                    Isolated client and provider wrapper
test/integration/query-http.test.ts       Queries with the real HTTP client
```

Details: [research.md](./research.md), [contract](./contracts/query.md).
