# Implementation Plan: Backend Contracts and Domain

**Branch**: `002-domain-contracts` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

Generate REST types from the four backend contracts with a drift check. Add domain entities with
distinct time units, and six pure functions.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: `openapi-typescript` 7.13 (development only)

**Storage**: N/A

**Testing**: Jest 30; type assertions are checked by `npm run typecheck`

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: `../specs` is read-only; nothing here is included in the app until it is imported

## Backend contracts

[instruments](../../../specs/002-home-list/contracts/instruments.openapi.yaml),
[auth](../../../specs/003-guest-auth/contracts/auth.openapi.yaml),
[watchlist](../../../specs/004-watchlist/contracts/watchlist.openapi.yaml),
[bars](../../../specs/005-price-history/contracts/bars.openapi.yaml), and the `Quote` schema of the
[stream](../../../specs/001-live-quotes/contracts/stream.asyncapi.yaml).

## Constitution Check

| Principle | Status |
|---|---|
| I, XI | Pass: one function per file, no wrappers |
| II | Pass: enforced by lint rules |
| III | Pass: backend order, resolution and windows are preserved, never computed |
| IV, V | Pass: pure functions, no instances |
| VII | Pass: generated types stay in transport code, enforced by lint |
| VI, VIII, IX | Not applicable yet |
| X, XII | Pass: tests first; the drift check is an added gate |

## Project Structure

```text
scripts/generate-api.mjs         Generates, or checks with --check
src/api/generated/               auth, instruments, watchlist, bars (never edited by hand)
src/domain/
├── brand.ts, time.ts
├── symbols/                     InstrumentSymbol, normalizeSymbol, getSubscriptionDiff
├── instruments/, watchlist/     entities
├── quotes/                      LiveQuote, calculatePriceChange, selectLatestQuote
└── history/                     Bar, BarsPage, getPreviousWindow, flattenBars
test/fixtures/                   typed responses
test/contracts/                  generated types against fixtures and domain values
```

**Structure Decision**: unit tests sit beside each function.

Details: [research.md](./research.md), [data-model.md](./data-model.md).
