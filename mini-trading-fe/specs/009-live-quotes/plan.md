# Implementation Plan: Live Quotes

**Branch**: `009-live-quotes` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

A subscription manager, a quote buffer and a small store, joined by one service and read through five hooks.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: `zustand` 5.1 (already installed)

**Storage**: memory only

**Testing**: Jest 30 with a fake socket and manual frames

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: no visual components; one store update per frame

## Constitution Check

| Principle | Status |
|---|---|
| I, XI | Pass: each module has one job |
| II, III | Pass: ordering and price change come from the domain |
| IV, V | Pass: frames, connection and store are injected |
| VI | Pass: the second and last planned Zustand store |
| VII | Pass: decoding stays in the protocol module |
| VIII | Pass: refused symbols are never requested in a loop |
| IX | Pass: this milestone implements it |
| X, XII | Pass: tests first, with render counts |

## Project Structure

```text
src/domain/quotes/is-same-quote.ts                        What counts as a change
src/shared/scheduling/frame.ts                            ScheduleFrame
src/streaming/subscriptions/subscription-manager.ts       Demand and messages
src/streaming/quotes/quote-buffer.ts                      Newest quote per symbol, once per frame
src/streaming/quotes/live-quotes.ts                       Joins connection, buffer and store
src/stores/live-quotes/live-quotes-store.ts               State per symbol
src/providers/{required-context,streaming-contexts}.ts    Contexts for the hooks
src/hooks/streaming/*.ts                                  The five hooks
```

Details: [research.md](./research.md), [contract](./contracts/live-quotes.md).
