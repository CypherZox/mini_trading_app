# Tasks: Interactive Stock Detail Candlestick Chart

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/](./contracts/), [quickstart.md](./quickstart.md)

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md, `.specify/memory/constitution.md`

**Tests**: Tests are MANDATORY for every service, store, adapter and hook (constitution X). They are written first and seen to fail for the expected reason.

**Order for each service**: public interface and dependencies → fixtures and test doubles → behavioural tests → confirm expected failure → implement → isolated tests pass → integrate with the immediate consumer → integration tests → quality gates → checklist.

**Organization**: Setup and foundation first, then one phase per user story, then polish. User phases requested for this feature are mapped onto that order: Foundation → US1/US2 historical MVP → US3 infinite history → US4 streaming, domain, synchronization and rendering → US5 recovery → US6 states → integration.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1–US6)
- Include exact file paths in descriptions

## Path Conventions

- **Source**: `src/`, with unit tests beside the code as `*.test.ts(x)`
- **Routes**: `src/app/` holds routes only, so tests and other modules MUST NOT go there
- **Shared test infrastructure**: `test/`

## Phase 1: Setup

**Purpose**: Confirm the installed stack, existing history pipeline and baseline gates before any chart work.

- [x] T001 Verify `expo ~58.1.4` and `lightweight-charts` `5.4.0` in `package.json`, then re-read `https://docs.expo.dev/versions/v58.0.0/`, `https://docs.expo.dev/llms.txt` and `https://docs.expo.dev/guides/dom-components/`
- [x] T002 Verify Lightweight Charts 5.4.0 APIs in `node_modules/lightweight-charts/dist/typings.d.ts`: `createChart`, `addSeries(CandlestickSeries)`, `setData`, `update`, `barsInLogicalRange`, `subscribeVisibleLogicalRangeChange`, `fitContent`, `layout.attributionLogo`
- [x] T003 Verify existing history integration in `src/hooks/history/use-price-history.ts`, `src/query/history/history-query-options.ts`, `src/api/history/history-api.ts`, `src/domain/history/get-history-cursor.ts` and `src/domain/history/flatten-bars.ts`
- [x] T004 Run baseline `npm run check:api`, `npm run typecheck`, `npm run lint` and `npm test -- --runInBand` from `mini-trading-fe/` and record suite counts
- [x] T005 Confirm `.specify/feature.json` points at `specs/014-stock-chart` and that `../specs` backend contracts remain untouched

**Checkpoint**: Installed APIs, existing history and baseline gates are known. No production chart code yet.

---

## Phase 2: Foundational

**Purpose**: Shared fixtures and test doubles that every later story needs. No user story work starts until this phase is complete.

- [x] T006 Add chart fixtures in `test/fixtures/chart.ts` for history bars, live minute/daily candles, provisional minutes and chart points, citing `data-model.md` `Bar.time`, `Live candle.kind`, `Live candle.time`, `Live candle.revised`, `Chart point.time`, `Chart point.open`, `Chart point.high`, `Chart point.low` and `Chart point.close`
- [x] T007 [P] Reuse `test/fakes/manual-frames.ts` and the injected clock from `test/helpers/application.tsx`; add a chart clock helper in `test/helpers/chart-clock.ts` if a fixed Unix-second clock is missing
- [x] T008 [P] Create fake chart, series and time-scale interfaces in `test/fakes/fake-chart.ts` covering `setData`, `update`, `barsInLogicalRange`, visible logical range, `fitContent` and `remove`
- [x] T009 [P] Create a mock Expo DOM boundary in `test/fakes/fake-chart-dom.ts` for serializable props, async `onReady` / `onNearHistoryStart` / `onRendererFailure`, and imperative batch application
- [x] T010 Add stream candle fixtures in `test/fixtures/stream-bars.ts` for minute, daily, revised and malformed `bars` messages, citing `data-model.md` `Live candle.symbol`, `Live candle.volume`, `Live candle.tradeCount` and `Live candle.vwap`

**Checkpoint**: Foundation ready. Historical chart work can start.

---

## Phase 3: User Story 1 - View historical candlesticks (Priority: P1) 🎯 MVP start

**Goal**: Replace the empty chart frame with an interactive candlestick chart of backend history.

**Independent Test**: Open detail with fake 1D history and no live candles. The existing frame shows rising and falling candles with wicks, readable axes and TradingView attribution. No fabricated prices appear.

### Tests for User Story 1

- [x] T011 [US1] Define chart-point mapping interface in `src/domain/chart/to-chart-points.ts` and write failing tests in `src/domain/chart/to-chart-points.test.ts` for chronological order, unique timestamps and Unix-second preservation, citing `data-model.md` `Chart point.time`, `Bar.time` and `Time`
- [x] T012 [US1] Confirm T011 fails because `src/domain/chart/to-chart-points.ts` is missing or incomplete
- [x] T013 [US1] Write failing renderer tests in `src/components/chart/stock-chart-dom.test.tsx` for initialization after a non-zero container, SSR guard, `setData` of ascending points, cleanup with `chart.remove()`, themed candle colours, axes and `layout.attributionLogo`
- [x] T014 [US1] Confirm T013 fails for the expected missing renderer reason in `src/components/chart/stock-chart-dom.test.tsx`
- [x] T015 [US1] Write failing wrapper tests in `src/components/chart/stock-chart.test.tsx` for loading, empty, success and error inside the preserved `chart-area` frame

### Implementation for User Story 1

- [x] T016 [US1] Implement `toChartPoints` in `src/domain/chart/to-chart-points.ts` and make T011 pass
- [x] T017 [US1] Implement the local `'use dom'` candlestick renderer in `src/components/chart/stock-chart-dom.tsx` with bundled `lightweight-charts`, `createChart(container, { autoSize: true })` and `chart.addSeries(CandlestickSeries, options)`
- [x] T018 [US1] Implement `src/components/chart/stock-chart.tsx` as the native wrapper: preserved frame tokens, loading/empty/success/error, NOTICE attribution and a working TradingView link
- [x] T019 [US1] Replace the empty placeholder in `src/components/detail/stock-detail-screen.tsx` with `StockChart`, keeping header, stats, `QuoteScopeBoundary` and `testID="chart-area"`
- [x] T020 [US1] Update placeholder assertions in `src/components/detail/stock-detail-screen.test.tsx` so the chart area is no longer required to be empty
- [x] T021 [US1] Verify isolated renderer and mapping tests, then `src/components/detail/stock-detail-screen.test.tsx`, still show header, star, stats and back behaviour

**Checkpoint**: A historical 1D candlestick chart can render independently of live candles.

---

## Phase 4: User Story 2 - Select a historical period (Priority: P1) 🎯 Historical MVP

**Goal**: Replace inert placeholder tabs with 1D, 1W, 1M, 3M, 1Y and 5Y, default 1D, each requesting backend history.

**Independent Test**: Select each of the six periods with fake history. Each request names only that period. A late previous response cannot overwrite the current selection. The live header keeps updating.

### Tests for User Story 2

- [x] T022 [US2] Write failing period tests in `src/components/detail/stock-detail-screen.test.tsx` for tabs `1D` `1W` `1M` `3M` `1Y` `5Y`, default `1D`, citing `data-model.md` `HistoryPeriod`
- [x] T023 [US2] Write failing history-hook integration tests in `src/hooks/chart/use-stock-chart.test.tsx` that `usePriceHistory(symbol, period)` requests `period` only and keeps the backend `HistoryResolution`
- [x] T024 [US2] Write failing rapid-selection tests in `src/components/detail/stock-detail-screen.test.tsx` for A→B→A and period switches that must ignore late previous responses
- [x] T025 [US2] Confirm T022–T024 fail against the current `15m` default and inert tabs

### Implementation for User Story 2

- [x] T026 [US2] Replace placeholder periods in `src/components/detail/stock-detail-screen.tsx` with `HistoryPeriod` tabs, default `1D`
- [x] T027 [US2] Connect `usePriceHistory` through `src/hooks/chart/use-stock-chart.ts` and pass loading, empty, success and error into `StockChart`
- [x] T028 [US2] Pass `isFocused` from `src/app/stock/[symbol].tsx` using the `useIsFocused` pattern in `src/app/index.tsx`
- [x] T029 [US2] Verify all six periods, cached reuse, rapid selection changes, and that changing period does not interrupt the live header in `src/components/detail/stock-detail-screen.test.tsx` and `src/hooks/chart/use-stock-chart.test.tsx`

**Checkpoint**: Historical chart MVP. Working candles and real period selection, still independent of live candles.

---

## Phase 5: User Story 3 - Load older chart history (Priority: P1)

**Goal**: Automatically load older candles when the user approaches the left edge, without moving the visible candles or zoom.

**Independent Test**: Pan toward the left edge. One older window is requested, the anchored candle and zoom stay put, and loading stops at `hasMore=false`. A failed older request keeps the chart and offers retry.

### Tests for User Story 3

- [x] T030 [US3] Write failing near-start tests in `src/components/chart/stock-chart.test.tsx` for `barsBefore < 10`, ten versus nine remaining bars, null ranges, empty datasets and short-series overscroll
- [x] T031 [US3] Write failing guard tests in `src/components/chart/stock-chart.test.tsx` for repeated viewport callbacks, one in-flight request, initial fit, resize, programmatic restore and stale `datasetId`
- [x] T032 [US3] Write failing pagination tests in `src/hooks/chart/use-stock-chart.test.tsx` for `loadOlder()`, `hasMore=false`, empty first window with older data, shifted returned windows and overlapping candles, citing `data-model.md` `BarsPage.hasMore`, `BarsPage.from` and `BarsPage.to`
- [x] T033 [US3] Write failing viewport tests in `src/components/chart/viewport-anchor.test.ts` for captured `logicalRange`, `anchorTime`, `anchorIndex` and fractional offset restoration, citing `data-model.md` `Viewport anchor.logicalRange`, `Viewport anchor.anchorTime` and `Viewport anchor.anchorIndex`
- [x] T034 [US3] Write failing tests in `src/hooks/history/use-price-history.test.tsx` for explicit retry after `olderError` and for a user scroll during an outstanding older request
- [x] T035 [US3] Confirm T030–T034 fail for the expected missing paging-guard and viewport reasons in `src/components/chart/stock-chart.test.tsx` and `src/components/chart/viewport-anchor.test.ts`

### Implementation for User Story 3

- [x] T036 [P] [US3] Implement viewport capture and restore helpers in `src/components/chart/viewport-anchor.ts`
- [x] T037 [US3] Implement the async near-start bridge in `src/components/chart/stock-chart-dom.tsx` using `subscribeVisibleLogicalRangeChange` and `barsInLogicalRange`
- [x] T038 [US3] Integrate existing `loadOlder` from `src/hooks/history/use-price-history.ts` in `src/hooks/chart/use-stock-chart.ts`; expose extra history metadata only if a guard cannot otherwise see completion
- [x] T039 [US3] Implement older-history retry and empty-window Load older in `src/components/chart/stock-chart.tsx`
- [x] T040 [US3] Verify no automatic pagination loops during initialization, resize, history replacement or viewport restoration, and that prepend does not reset zoom or position, in `src/components/chart/stock-chart.test.tsx`

**Checkpoint**: Older history loads once per approach, preserves the viewport, and stops at the backend end of history.

---

## Phase 6: User Story 4 - Follow live stock movement (Priority: P1)

**Goal**: Keep the latest candle current from live quotes and feature 006 candles without refreshing the page.

**Independent Test**: After history loads, deliver live prices and candles. The latest candle updates without a page refresh, a completed minute replaces a provisional minute, and a correction uses its original timestamp. The viewport stays put when reading older data.

### Channel-aware streaming

- [x] T041 [US4] Define extended protocol types in `src/streaming/protocol/messages.ts` for optional `channels`, `bars` messages and `error.channel`
- [x] T042 [US4] Write failing protocol tests in `src/streaming/protocol/protocol.test.ts` for channel encoding, minute and daily decoding, corrections, malformed candles and channel-specific `symbol_limit`, citing `data-model.md` `Live candle` fields
- [x] T043 [US4] Confirm T042 fails against the current decoder that ignores `bars`
- [x] T044 [US4] Implement decoding in `src/streaming/protocol/decode-server-message.ts` and make T042 pass
- [x] T045 [US4] Write failing subscription tests in `src/streaming/subscriptions/subscription-manager.test.ts` for list/detail overlap, focus and blur, detail symbol changes, period changes without resubscribe, partial channel rejection and reconnect restoration, citing `data-model.md` `Subscription demand`
- [x] T046 [US4] Confirm T045 fails against the current prices-only manager in `src/streaming/subscriptions/subscription-manager.test.ts`
- [x] T047 [US4] Implement channel demand in `src/streaming/subscriptions/subscription-manager.ts`, preserving handles, scope retention, microtask coalescing, 30-symbol batches, removals before additions and ready restoration
- [x] T048 [US4] Update `src/streaming/quotes/live-quotes.ts` so a quotes or bars refusal does not `markFailed` the whole symbol
- [x] T049 [US4] Wire channel-aware subscriptions through `src/runtime/create-app-runtime.ts`, `src/providers/streaming-contexts.ts` and `src/hooks/streaming/use-quote-subscriptions.ts` without opening a second socket
- [x] T050 [US4] Verify isolated protocol and subscription tests, then list-row prices-only behaviour still works in `src/streaming/protocol/protocol.test.ts` and `src/streaming/subscriptions/subscription-manager.test.ts`

### Pure candle calculations

- [x] T051 [P] [US4] Write failing tests in `src/domain/chart/quote-time.test.ts` for millisecond-to-second conversion and minute identification, citing `data-model.md` `Time` and `Provisional minute.time`
- [x] T052 [P] [US4] Write failing tests in `src/domain/chart/bucket.test.ts` for 5Min, 30Min and 1Hour alignment from backend bar times, citing `data-model.md` `Aggregation`
- [x] T053 [P] [US4] Write failing tests in `src/domain/chart/provisional-minute.test.ts` for the first quote, later high/low/close updates, stale quote rejection, closed-minute rejection and prior-session snapshot rejection, citing `data-model.md` `Provisional minute.open`, `Provisional minute.high`, `Provisional minute.low`, `Provisional minute.close` and `Provisional minute.asOf`
- [x] T054 [P] [US4] Write failing tests in `src/domain/chart/authoritative-candle.test.ts` for replacement, same-minute corrections, a correction that reduces a previous high, insertion of a missing minute, distinct minutes in one batch and out-of-order arrivals, citing `data-model.md` `Live candle.revised`
- [x] T055 [P] [US4] Write failing tests in `src/domain/chart/aggregate-candles.test.ts` for volume, trade count, weighted VWAP, zero-volume VWAP, no-trade gaps, daily replacement, weekly aggregation, Monday New York boundaries and DST, citing `data-model.md` `Aggregation.time`, `Aggregation.open`, `Aggregation.high`, `Aggregation.low`, `Aggregation.close`, `Aggregation.volume`, `Aggregation.tradeCount` and `Aggregation.vwap`
- [x] T056 [US4] Confirm T051–T055 fail because the pure chart domain modules under `src/domain/chart/` are missing
- [x] T057 [US4] Implement `src/domain/chart/quote-time.ts`, `src/domain/chart/bucket.ts`, `src/domain/chart/provisional-minute.ts`, `src/domain/chart/authoritative-candle.ts` and `src/domain/chart/aggregate-candles.ts`
- [x] T058 [US4] Verify isolated domain tests under `src/domain/chart/` pass with a fixed clock and no React, Query or socket imports

### History and live synchronization

- [x] T059 [US4] Define `createChartCoordinator` in `src/streaming/chart/chart-coordinator.ts` with injected clock, frame scheduler, connection listener, Query history snapshot, explicit-window fetcher and generation identity, citing `data-model.md` `Coordinator state.generation`, `Coordinator state.minutes`, `Coordinator state.days`, `Coordinator state.provisional`, `Coordinator state.buffering`, `Coordinator state.channelStatus`, `Coordinator state.chartPoints` and `Coordinator state.liveEdge`
- [x] T060 [US4] Write failing coordinator tests in `src/streaming/chart/chart-coordinator.test.ts` for buffering while history loads, quote arrival before history completes, and history loading with no active stream
- [x] T061 [US4] Write failing window-query tests in `src/query/history/history-window-query-options.test.ts` for `1Min` bootstrap, current-week `1Day` bootstrap, `from < to`, `to` not after now and the 2,000-bar bound, citing `data-model.md` `HistoryResolution` and `Time`
- [x] T062 [US4] Write failing coordinator tests in `src/streaming/chart/chart-coordinator.test.ts` for partial historical candle replacement, history arriving after newer live events, live data during pagination, stale A→B→A generations, bounded minute retention and correction recovery outside the retained window
- [x] T063 [US4] Confirm T060–T062 fail for the expected missing coordinator and window-query reasons in `src/streaming/chart/chart-coordinator.test.ts` and `src/query/history/history-window-query-options.test.ts`
- [x] T064 [P] [US4] Add `queryKeys.barWindow` in `src/query/client/query-keys.ts` and cover it in `src/query/client/query-keys.test.ts`
- [x] T065 [US4] Implement `src/query/history/history-window-query-options.ts` using `HistoryApi.getBars`, Query cancellation and the shared retry policy
- [x] T066 [US4] Implement synchronization in `src/streaming/chart/chart-coordinator.ts` and make T060 and T062 pass
- [x] T067 [US4] Integrate injected quote and bar sources from the existing connection in `src/hooks/chart/use-stock-chart.ts`; fold every accepted detail quote into the provisional minute before the latest-quote buffer collapses samples
- [x] T068 [US4] Verify `src/streaming/chart/chart-coordinator.test.ts` keeps REST history in Query and never copies it into Zustand

### Incremental rendering

- [x] T069 [US4] Write failing render-batch tests in `src/streaming/chart/chart-coordinator.test.ts` for one frame publication from many quotes and for preserving distinct candle timestamps in one frame
- [x] T070 [US4] Write failing DOM update tests in `src/components/chart/stock-chart-dom.test.tsx` for same-time update, append, earlier correction with `update(bar, true)`, missing historical insert via `setData`, delayed readiness, reset racing with live updates and remount replay
- [x] T071 [US4] Write failing viewport tests in `src/components/chart/stock-chart.test.tsx` for live-edge following and for reading earlier history without snapping back to now
- [x] T072 [US4] Confirm T069–T071 fail for the expected missing batch and imperative-update reasons in `src/streaming/chart/chart-coordinator.test.ts` and `src/components/chart/stock-chart-dom.test.tsx`
- [x] T073 [US4] Implement typed `useDOMImperativeHandle` updates in `src/components/chart/stock-chart-dom.tsx`
- [x] T074 [US4] Publish one ordered coordinator batch per animation frame from `src/streaming/chart/chart-coordinator.ts`
- [x] T075 [US4] Verify `setData` is not called per tick and that a header price change in `src/components/detail/stock-detail-screen.tsx` does not recreate the chart

**Checkpoint**: Live following works on the existing socket. Historical scrolling does not interrupt live ingestion.

---

## Phase 7: User Story 5 - Recover from interrupted live data (Priority: P1)

**Goal**: Keep loaded history after a disconnect and restore missed candles after reconnect or foreground return.

**Independent Test**: Interrupt the live connection across a candle boundary, then restore it. Last successful history remains, missed candles return, and a refused optional channel leaves the other channels usable.

### Tests for User Story 5

- [x] T076 [US5] Write failing recovery tests in `src/streaming/chart/chart-coordinator.test.ts` for socket disconnection, upstream `reconnecting → live`, foreground recovery, recovery across multiple candle boundaries, long gaps and overlapping reconnect triggers
- [x] T077 [US5] Write failing channel-refusal tests in `src/streaming/quotes/live-quotes.test.ts` and `src/streaming/chart/chart-coordinator.test.ts` for rejected `bars` with prices still available and rejected `quotes` with candles still available
- [x] T078 [US5] Write failing lifecycle tests in `src/components/detail/stock-detail-screen.test.tsx` for history-only symbols, focus changes, repeated mount/unmount, and cleanup of frames, listeners and chart instances
- [x] T079 [US5] Confirm T076–T078 fail for the expected missing recovery and cleanup reasons in `src/streaming/chart/chart-coordinator.test.ts` and `src/components/detail/stock-detail-screen.test.tsx`

### Implementation for User Story 5

- [x] T080 [US5] Implement recovery and stale-state handling in `src/streaming/chart/chart-coordinator.ts`, including bounded repair windows and period reseed for long gaps
- [x] T081 [US5] Observe upstream recovery from `src/stores/connection/connection-store.ts` and foreground from the existing lifecycle; do not add a second status channel
- [x] T082 [US5] Release detail channels on blur or unmount in `src/hooks/chart/use-stock-chart.ts` and `src/app/stock/[symbol].tsx`, preserving prices still needed by list rows
- [x] T083 [US5] Retry refused optional channels on the next focus in `src/streaming/subscriptions/subscription-manager.ts`
- [x] T084 [US5] Verify history remains chartable for history-only symbols and that unmount leaves no orphaned chart, callback or frame in `src/components/detail/stock-detail-screen.test.tsx`

**Checkpoint**: Interrupted live data recovers without losing the history the user was viewing.

---

## Phase 8: User Story 6 - Understand chart states (Priority: P2)

**Goal**: Make loading, empty, error, paging, live interruption and renderer failure distinguishable without changing the frame size.

**Independent Test**: Drive each listed state independently. The frame keeps its dimensions, the matching status or retry is shown, and period selection, chart description, status and retry remain accessible.

### Tests for User Story 6

- [x] T085 [US6] Write failing state tests in `src/components/chart/stock-chart.test.tsx` for initial loading, success, empty history, initial error and retry, loading older, older error and retry, no additional history, live interruption, bars unavailable and renderer failure, citing `data-model.md` `Chart UI state`
- [x] T086 [US6] Write failing accessibility tests in `src/components/detail/stock-detail-screen.test.tsx` for period controls, chart description, status information and retry actions
- [x] T087 [US6] Confirm T085–T086 fail for the expected missing state and accessibility reasons in `src/components/chart/stock-chart.test.tsx`

### Implementation for User Story 6

- [x] T088 [US6] Implement compact loading, empty, error, older-load, older-retry, live-interruption and renderer-failure feedback in `src/components/chart/stock-chart.tsx`
- [x] T089 [US6] Keep `space.chartHeight` 292, `radius.card`, `color.chartSurface` and the existing border in every state in `src/components/chart/stock-chart.tsx` and `src/components/detail/stock-detail-screen.tsx`
- [x] T090 [US6] Add accessible chart summary and period controls in `src/components/chart/stock-chart.tsx` and `src/components/ui/period-tabs.tsx` without announcing every live tick
- [x] T091 [US6] Verify surrounding detail behaviour remains unchanged in `src/components/detail/stock-detail-screen.test.tsx`: header price, Today change, star, stats, back and unknown-symbol screen

**Checkpoint**: Every chart state is independently visible and accessible inside the unchanged frame.

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: End-to-end verification, documentation and quality gates.

- [x] T092 Add an integration test in `test/integration/stock-chart.test.tsx` for the complete detail flow with fake REST and fake sockets
- [x] T093 Verify historical and live candle agreement in `test/integration/stock-chart.test.tsx` using feature 006 merge fixtures
- [x] T094 Verify there is no duplicate socket or REST pipeline, and that historical REST data is absent from Zustand, in `test/integration/stock-chart.test.tsx`
- [x] T095 Verify subscription release on navigation and historical paging performance in `test/integration/stock-chart.test.tsx`
- [x] T096 [P] Update `docs/data-layer.md` with chart hooks, focus ownership, pagination trigger, fallback states and live merge behaviour
- [x] T097 [P] Update superseded frontend references in `specs/013-stock-detail/spec.md` and related 013 docs so the empty chart and inert tabs point at feature 014
- [ ] T098 Manually verify the chart on iOS using `specs/014-stock-chart/quickstart.md`; record the result or that the target was unavailable
- [ ] T099 Manually verify the chart on Android using `specs/014-stock-chart/quickstart.md`; record the result or that the target was unavailable
- [x] T100 Manually verify the chart on web using `specs/014-stock-chart/quickstart.md`; record CORS and `ALLOWED_ORIGINS` limitations if the backend origin blocks the browser
- [x] T101 Verify gesture interaction with the parent `ScrollView` in `src/components/ui/screen.tsx`, plus attribution logo, NOTICE and TradingView link
- [x] T102 Run `npm run check:api`, `npm run typecheck`, `npm run lint` and `npm test -- --runInBand`; if Watchman fails, rerun `npm test -- --runInBand --watchman=false` and record suite and test counts

**Checkpoint**: Automated gates pass. Manual platform checks are recorded, including unavailable targets.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup; blocks all user stories
- **US1 (Phase 3)**: Depends on Foundation
- **US2 (Phase 4)**: Depends on US1 chart frame and renderer
- **US3 (Phase 5)**: Depends on US1/US2 historical chart
- **US4 (Phase 6)**: Depends on US1/US2; streaming, domain, coordinator and rendering are sequential inside the story
- **US5 (Phase 7)**: Depends on US4 live synchronization
- **US6 (Phase 8)**: Depends on US1–US5 so every state has a real source
- **Polish (Phase 9)**: Depends on all desired stories

### User Story Dependencies

- **US1 (P1)**: After Foundation. MVP start. Independently testable with fake history and no live candles
- **US2 (P1)**: After US1. Completes the historical MVP
- **US3 (P1)**: After US2. Independently testable by panning a loaded historical chart
- **US4 (P1)**: After US2. Independently testable with fake quotes and bars after history loads
- **US5 (P1)**: After US4. Independently testable by interrupting and restoring the fake socket
- **US6 (P2)**: After the states exist in US1–US5. Independently testable by driving each state

### Within Each User Story

- Tests MUST be written and FAIL before implementation
- Pure domain before coordinator
- Protocol and subscriptions before live merge
- Coordinator before incremental DOM updates
- Story checkpoint before the next priority

### Parallel Opportunities

- T007, T008 and T009 can run in parallel after T006
- T051–T055 domain test files can be written in parallel
- T064 can proceed beside coordinator tests once window contracts are fixed
- T096 and T097 documentation updates can run in parallel after behaviour is delivered
- Manual iOS, Android and web checks T098–T100 can run in parallel where targets exist

---

## Parallel Example: Foundational doubles

```bash
Task: "Reuse manual frames and add test/helpers/chart-clock.ts"
Task: "Create test/fakes/fake-chart.ts"
Task: "Create test/fakes/fake-chart-dom.ts"
```

## Parallel Example: User Story 4 domain tests

```bash
Task: "Write src/domain/chart/quote-time.test.ts"
Task: "Write src/domain/chart/bucket.test.ts"
Task: "Write src/domain/chart/provisional-minute.test.ts"
Task: "Write src/domain/chart/authoritative-candle.test.ts"
Task: "Write src/domain/chart/aggregate-candles.test.ts"
```

---

## Implementation Strategy

### MVP First

1. Complete Phase 1 Setup and Phase 2 Foundation
2. Complete US1 historical candles
3. Complete US2 real periods
4. **STOP and VALIDATE** the historical chart MVP independently of live candles

### Incremental Delivery

1. Foundation ready
2. US1 → historical candles
3. US2 → period selection → historical MVP
4. US3 → older history
5. US4 → live following
6. US5 → recovery
7. US6 → states and accessibility
8. Polish, docs and gates

### Suggested MVP scope

US1 + US2: a working historical candlestick chart with the six real periods, default 1D, independent of live candles.

---

## Requirements Traceability

| Requirement | Tasks |
|---|---|
| FR-001–FR-008 chart display, platforms, attribution, no fabricated candles | T011–T021, T101 |
| FR-009–FR-014 periods, backend resolution, late responses, live header | T022–T029 |
| FR-015–FR-023 older history, one request, viewport, `hasMore`, retry, Load older | T030–T040 |
| FR-024–FR-034 live connection, channels, provisional minutes, aggregation, frame updates | T041–T075 |
| FR-035–FR-040 recovery, stale indication, focus release, partial refusal, history-only symbols | T076–T084 |
| FR-041–FR-044 independent states, stable frame, accessibility | T085–T091 |
| FR-045 preserved 013 behaviour | T019–T021, T091 |
| SC-001–SC-008 and required scenarios 1–14 | T029, T040, T075, T084, T092–T095 |
| Constitution X test-first services | T011–T015, T022–T025, T030–T035, T042–T046, T051–T056, T060–T063, T069–T072, T076–T079, T085–T087 |
| `docs/data-layer.md` and superseded 013 references | T096, T097 |
| Quality gates | T004, T102 |

### Data-model coverage

Every constrained field in [data-model.md](./data-model.md) is cited by at least one implementing or test task above: `HistoryPeriod`, `HistoryResolution`, `Bar.time`, `BarsPage.from`, `BarsPage.to`, `BarsPage.hasMore`, all `Live candle` fields, all `Provisional minute` fields, all `Chart point` fields, all `Aggregation` fields, all `Coordinator state` fields, all `Viewport anchor` fields, `Chart UI state`, `Subscription demand` and `Time`.

---

## Final Verification Checklist

- [x] Historical 1D chart replaces the empty placeholder
- [x] All six periods request backend history; default is 1D
- [x] Rapid symbol or period changes cannot show the previous selection
- [x] Older history loads once near the left edge and preserves viewport
- [x] Live quotes and candles update the latest candle without a full `setData` per tick
- [x] Recovery restores missed candles and keeps history
- [x] Partial channel refusal leaves the other channels usable
- [x] Chart states keep the 292-point frame
- [x] Header, watchlist, stats and back still work
- [x] Attribution logo, NOTICE and TradingView link are present
- [x] `npm run check:api`, `npm run typecheck`, `npm run lint` and `npm test -- --runInBand` pass
- [x] Manual iOS, Android and web results are recorded, including unavailable targets and web CORS limits

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to spec user stories US1–US6
- Verify tests fail before implementing
- Do not commit or push; this milestone stops for owner review
- Do not edit `../specs` backend contracts or generated REST DTOs
- Do not add dependencies unless a verified gap appears

## Evidence (2026-12-20)

- Baseline before the feature: 562 tests in 51 suites. Now: 777 tests in 66 suites, also with `--runInBand`. `check:api`, `typecheck` and `lint` pass.
- T098 is open: the iOS simulator passed what it could show, but touches need a person. T099 is open: there is no Android build of the app. The results are in [quickstart.md](./quickstart.md).
