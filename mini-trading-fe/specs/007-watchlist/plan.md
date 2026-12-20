# Implementation Plan: Watchlist

**Branch**: `007-watchlist` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

An API adapter with three operations, one query, two mutations that run one at a time, and six hooks.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: `@tanstack/react-query` 5.108 (already installed)

**Storage**: memory only

**Testing**: Jest 30, React Native Testing Library 14

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: no persistence, no Zustand, no visual components

## Constitution Check

| Principle | Status |
|---|---|
| I, XI | Pass: queueing and pending state come from the library |
| II, III | Pass: the backend decides order, limit and content |
| IV, V | Pass: the API comes from a factory through context |
| VI | Pass: Query is the only owner |
| VII | Not applicable |
| VIII | Pass: changes are never repeated automatically |
| IX | Not applicable |
| X, XII | Pass: tests first |

## Project Structure

```text
src/api/watchlist/decode-watchlist.ts                Response to domain
src/api/watchlist/watchlist-api.ts                   createWatchlistApi
src/query/watchlist/watchlist-query-options.ts       The read
src/query/watchlist/watchlist-mutation-options.ts    The two changes and their cache work
src/hooks/watchlist/*.ts                             The six hooks
test/helpers/feature-api.tsx                         Provider wrapper with a fake API
```

Details: [research.md](./research.md), [contract](./contracts/watchlist.md).
