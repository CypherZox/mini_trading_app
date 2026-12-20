# Implementation Plan: Instruments

**Branch**: `006-instruments` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

An API adapter that validates and maps `GET /v1/instruments`, one query, and three hooks that select from it.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: `@tanstack/react-query` 5.108 (already installed)

**Storage**: memory only

**Testing**: Jest 30, React Native Testing Library 14

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: no visual components, no client-side ranking

## Constitution Check

| Principle | Status |
|---|---|
| I, XI | Pass: one query and three small hooks |
| II, III | Pass: the backend's list is kept as it is |
| IV, V | Pass: the API is created by a factory and supplied through context |
| VI | Pass: Query is the only owner of the list |
| VII | Not applicable: no live prices here |
| VIII | Pass: uses the shared client and retry policy |
| IX | Not applicable |
| X, XII | Pass: tests first |

## Project Structure

```text
src/api/instruments/decode-instrument-list.ts        Response to domain
src/api/instruments/instruments-api.ts               createInstrumentsApi
src/query/instruments/instruments-query-options.ts   Key and request
src/providers/feature-api-context.ts                 FeatureApiContext, useFeatureApi
src/hooks/instruments/*.ts                           The three hooks
test/helpers/api-client.ts                           API client with fake responses
```

Details: [research.md](./research.md), [contract](./contracts/instruments.md).
