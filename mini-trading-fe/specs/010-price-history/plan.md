# Implementation Plan: Price History

**Branch**: `010-price-history` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

An API adapter with three request modes, one infinite query, and one hook.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: `@tanstack/react-query` 5.108 (already installed)

**Storage**: memory only

**Testing**: Jest 30, React Native Testing Library 14, with React Compiler

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: no chart types, no built bars, no Zustand

## Constitution Check

| Principle | Status |
|---|---|
| I, XI | Pass: one query and one hook |
| II, III | Pass: windows and merging are pure domain functions |
| IV, V | Pass: the API comes from a factory through context |
| VI | Pass: Query is the only owner |
| VII | Pass: the adapter validates and maps only |
| VIII | Pass: shared client and retry policy |
| IX | Not applicable |
| X, XII | Pass: tests first |

## Project Structure

```text
src/api/history/decode-bars-page.ts              Response to domain
src/api/history/history-api.ts                   createHistoryApi
src/query/history/history-query-options.ts       Paging
src/hooks/history/use-price-history.ts           The hook
```

Details: [research.md](./research.md), [contract](./contracts/price-history.md).
