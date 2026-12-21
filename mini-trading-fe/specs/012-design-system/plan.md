# Implementation Plan: Design System

**Branch**: `012-design-system` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

Tokens and shared controls from the Trade design, then the Most active page.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: Expo 58, Expo Router, Mulish via `@expo-google-fonts/mulish`

**Storage**: none

**Testing**: Jest 30, React Native Testing Library 14

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: screens use hooks only; no invented company names; no backend change

## Constitution Check

| Principle | Status |
|---|---|
| I, XI | Pass: tokens, controls and one page |
| II, III | Pass: formatting is pure; ranking stays with the backend |
| IV, V | Pass: no new module-level services |
| VI | Pass: the page reads Query and live quotes through hooks |
| VII, VIII, IX | Pass: existing data layer |
| X, XII | Pass: tests first |

## Project Structure

```text
src/theme/tokens.ts
src/app/_layout.tsx
src/components/ui/
src/components/trade/
src/domain/format/
src/app/index.tsx
assets/images/watchlist-star.svg
```

Details: [research.md](./research.md), [data-model.md](./data-model.md), [contract](./contracts/design-system.md).
