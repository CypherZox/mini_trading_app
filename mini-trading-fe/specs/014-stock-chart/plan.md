# Implementation Plan: Interactive Stock Detail Candlestick Chart

**Branch**: `0013-tv-lightweight-charting` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

Replace the empty detail chart with a TradingView Lightweight Charts candlestick view of backend history. Period tabs request the six real periods. Older history loads from the existing infinite query when the viewport nears the left edge. Live quotes and feature 006 candles update the current candle on the existing socket. A focused coordinator joins Query history with buffered live data and publishes at most one chart batch per frame. The renderer is a local Expo DOM component. Production code is not changed in this planning step.

## Technical Context

**Language/Version**: TypeScript 6.0, strict, `noUncheckedIndexedAccess`

**Primary Dependencies**: Expo SDK 58 (`expo ~58.1.4`), Expo Router, React Native 0.88, `lightweight-charts` 5.4.0, TanStack Query 5, Zustand 5. No new package is required.

**Storage**: memory only. History stays in Query. Live quotes and connection status stay in the existing Zustand stores. Candle buffers live in a disposable coordinator instance.

**Testing**: Jest 30, React Native Testing Library 14, existing `createTestApplication`, fake REST, fake sockets, manual frames, fake chart bridge

**Target Platform**: iOS, Android, web

**Project Type**: Expo mobile app with web support

**Performance Goals**: at most one chart publish per animation frame; no full-history DOM replacement on a quote; one older-history request at a time; one socket

**Constraints**: backend owns periods, resolutions, sessions and contracts; no second socket; no REST history copied into Zustand; DOM chart must survive web SSR; TradingView attribution required; web CORS and `ALLOWED_ORIGINS` limits remain

**Scale/Scope**: one detail chart, one candle symbol at a time, six periods, existing history paging

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Before research | After design |
|---|---|---|
| I Single responsibility | Pass: renderer, Query, socket, subscriptions, coordinator and domain stay separate | Pass |
| II Pure domain | Pass: merge, buckets, provisional minutes and time conversion are pure | Pass |
| III Backend authority | Pass: periods, windows, resolutions and sessions stay on the backend | Pass |
| IV Explicit DI | Pass: coordinator and extended services take every dependency as a factory argument | Pass |
| V No module-level instances | Pass: buffers and chart instances are created by factories or DOM mount, never at module scope | Pass |
| VI One owner per state | Pass: Query keeps REST history; Zustand keeps quotes and connection; coordinator keeps live candle buffers | Pass |
| VII Thin adapters | Pass: protocol decode and history decode stay adapters | Pass |
| VIII Predictable networking | Pass: REST stays on the shared client; optional channel retry is bounded to next focus | Pass |
| IX Efficient real-time | Pass with a recorded note: the quote store still keeps the latest quote; the coordinator folds every accepted detail quote into the provisional minute before frame publish, because the quote buffer would otherwise drop intra-frame highs and lows | Pass |
| X Testability first | Pass: domain, protocol, coordinator and renderer each have a fakeable interface | Pass |
| XI Simplicity and reuse | Pass: reuse history query, connection, PeriodTabs, tokens and focus pattern | Pass |
| XII Quality gates | Pass: typecheck, lint, tests, and `check:api` because the stream contract surface changes | Pass |

No constitution violation needs an exception. The quote-folding note is an addition beside the existing latest-quote store, not a second owner of header prices.

## Project Structure

### Documentation (this feature)

```text
specs/014-stock-chart/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── README.md
│   ├── history.md
│   ├── stream.md
│   └── chart.md
└── tasks.md             # created later by /speckit-tasks
```

### Source Code (repository root)

```text
src/app/stock/[symbol].tsx                         pass isFocused
src/app/index.tsx                                  existing focus pattern, unchanged
src/components/detail/stock-detail-screen.tsx      real periods, chart child, focused demand
src/components/chart/stock-chart.tsx               native wrapper, states, attribution, paging guards
src/components/chart/stock-chart-dom.tsx           'use dom' Lightweight Charts renderer
src/components/ui/period-tabs.tsx                  reused
src/domain/chart/                                  pure candle, bucket, provisional and merge functions
src/domain/history/                                existing Bar, flattenBars, HistoryCursor
src/hooks/history/use-price-history.ts             reuse; expose metadata only if a guard needs it
src/hooks/chart/use-stock-chart.ts                 binds Query history, coordinator and focus
src/query/history/history-query-options.ts         unchanged period paging
src/query/history/history-window-query-options.ts  explicit bootstrap and recovery windows
src/query/client/query-keys.ts                     add barWindow key
src/streaming/protocol/messages.ts                 channels, bars, error.channel
src/streaming/protocol/decode-server-message.ts    decode bars and channel-specific errors
src/streaming/subscriptions/subscription-manager.ts channel demand
src/streaming/quotes/live-quotes.ts                do not fail a symbol for optional-channel refusal
src/streaming/chart/chart-coordinator.ts           buffer, merge, recover, publish
src/runtime/create-app-runtime.ts                  wire coordinator dependencies
docs/data-layer.md                                 update hooks, focus, paging and live merge after implementation
```

**Structure Decision**: keep Expo Router screens in `src/app/`, UI in `src/components/`, pure rules in `src/domain/`, REST in Query, socket transport in `src/streaming/`. The DOM renderer is isolated because Lightweight Charts needs a canvas. Tests stay next to the units they cover, plus the existing harness under `test/`.

## Design

### Ownership

```text
Detail route (focus flag)
  StockDetailScreen
    header quotes          existing live-quote hooks
    PeriodTabs             HistoryPeriod, default 1D
    usePriceHistory        Query period + older pages
    useStockChart          coordinator session
      ChartCoordinator     live buffers, merge, recovery
      StockChart           states, paging guards, attribution
        StockChartDom      Lightweight Charts
```

TanStack Query remains the owner of REST history. The coordinator reads Query snapshots and explicit window results. It never writes ticks into the Query cache. The quote store remains the owner of header prices.

### Historical data

Initial detail load uses `usePriceHistory(symbol, '1D')`, which requests `period=1D`. Other tabs request their period only. The exclusive cursor retrieves up to 200 older candles across gaps. The hook exposes `oldestFrom`
and `isFetching`. It queues one scroll during a refresh, discarding it on blur or selection change.
`loadOlder()` returns void. It uses `fetchNextPage({ cancelRefetch: false })` once idle.
The chart uses the cursor to identify the request. A non-progressing page or changed resolution
raises `history_not_older`. Merging keeps one candle per time with the newer page taking precedence.

Bootstrap and recovery use `historyWindowQueryOptions` with keys that include symbol, resolution, from and to. Windows stay within 2,000 bars. `1Min` is used only on those explicit windows.

### Streaming and demand

Extend the current decoder and message types to AsyncAPI 0.3.0. Default subscribe remains prices-only, so list rows keep working. Focused detail acquires `prices`, `quotes` and `bars` for one symbol. The subscription manager unions demand by symbol and channel, coalesces in a microtask, batches to 30 symbols, restores on ready, and sends removals first.

If a list row still needs prices, detail blur unsubscribes only quotes and bars. A `symbol_limit` on quotes or bars does not mark the quote failed. Optional refusals retry on the next focus.

The coordinator listens to the same connection. It also observes the connection store for upstream recovery, because the connection manager already consumes `status`.

### Live merge

Follow [`../specs/006-live-bars/quickstart.md`](../../../specs/006-live-bars/quickstart.md) §2.

- Buffer quotes and bars before history returns.
- Convert `asOf` from milliseconds once; bucket with `asOf`.
- Provisional minute: first price sets OHLC; later prices move close and extremes; volume fields stay absent.
- Authoritative minute replaces the provisional minute and any earlier version of that timestamp.
- `5Min` / `30Min` / `1Hour`: load `1Min` from the current bucket start to now, merge by minute, rebuild dirty buckets. Do not add minutes on top of an already aggregated partial bar.
- `1Day`: replace by the daily event time.
- `1Week`: load current-week `1Day` bars, replace today with the running daily event, aggregate. Week starts Monday New York midnight.
- Gaps stay empty.
- Corrections outside retained coverage fetch that window, then rebuild.
- On reconnect, foreground or upstream `live`, resume buffering, reload from the last held minute inclusive, dedupe overlapping recoveries, and reseed the period if the gap is too long for bounded windows.
- Keep the last successful chart if recovery fails.

Publish one ordered batch per frame: replace, update last, or historical update.

### Renderer

`'use dom'` component, bundled `lightweight-charts`, `createChart(..., { autoSize: true })`, `addSeries(CandlestickSeries, ...)`. Create the chart only after mount and a non-zero container. Guard SSR.

The native wrapper passes serializable points and a `datasetId`. Ready, near-start and failure travel as top-level async actions. Incremental updates use `useDOMImperativeHandle`. Stale dataset ids are ignored. Unmount unsubscribes the range listener, cancels work and calls `chart.remove()`.

`setData` for replace. `update` for last or append. `update(bar, true)` for an earlier existing bar. Missing historical insert rebuilds with `setData` and restores the viewport. `fitContent` only for a new selection.

Near-start uses `barsBefore < 10`, including negative `barsBefore` on a short series. Guards run before the bridge. Prepend restores the captured candle time and fractional offset from the real index change.

Colours come from existing tokens. Axis labels use New York time for intraday points and keep backend dates for daily and weekly points. Attribution logo, NOTICE text and TradingView link stay visible.

The chart sits in the existing 292-point frame inside `Screen`'s vertical `ScrollView`. Disable DOM scrolling so the page can still move vertically. Header renders must not remount the DOM chart.

### Screen states

The frame always keeps its size. Independent states cover initial load, success, empty history, initial error, older load, older error, no more history, live interruption, bars unavailable and renderer failure. Empty first window with older history shows Load older. Period tabs, chart description, status and retry are accessible. Live ticks do not announce themselves.

### Tests

Write failing tests first.

| Layer | Double |
|---|---|
| Domain | Fixed timestamps, including New York DST and Monday week start |
| Protocol / subscriptions | Fake connection send/receive |
| History windows | Fake `HistoryApi` and isolated Query client |
| Coordinator | Manual frames, injected clock, fake history snapshots |
| Renderer | Fake chart, series and time scale; mock DOM bridge |
| Screen | `createTestApplication` |

Cover the spec's 14 required scenarios, plus short-series overscroll, empty first window Load older, and period change without resubscribe.

Manual matrix: [quickstart.md](./quickstart.md).

### Implementation notes for later

- Update feature 013 tests that still expect an empty `chart-area` and default `15m`.
- Update `docs/data-layer.md` and the leftover 15-symbol wording after the code exists.
- Do not edit `../specs` or generated REST DTOs.
- Do not add a dependency unless a verified gap appears. None is expected.

## Complexity Tracking

None. The DOM renderer is required by the chosen chart library, not an extra architecture layer.
