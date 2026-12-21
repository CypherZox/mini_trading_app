# Stock detail chart · Spec Kit prompts

Run the four blocks in order from `mini-trading-fe/`. Copy one complete block at a time into the project's Claude Code Spec Kit integration. The installed commands use hyphens. Review each generated artifact before moving on. These prompts do not run the feature workflow themselves.

**Feature directory** · `specs/014-stock-chart`. At authoring time the branch is `0013-tv-lightweight-charting` and the active Spec Kit pointer still names `013-stock-detail`. Keep the existing branch. The first command sets the new feature directory independently of the branch number.

## Decisions behind the prompts

- **Older bars require application code.** TradingView's [infinite history example](https://tradingview.github.io/lightweight-charts/examples/data/infinite-history) uses a visible-range callback to request more data. The app already has [loadOlder](../src/hooks/history/use-price-history.ts) and [history query options](../src/query/history/history-query-options.ts). The missing work is the trigger, request guard and viewport preservation.
- **Live prices and candles have different jobs.** The [backend merge rules](../../specs/006-live-bars/quickstart.md#2-client-rules-for-the-frontend) now cover both. A quote moves a provisional open minute. An actual minute candle replaces it. Day and week candles use authoritative daily data. A quote alone cannot supply volume or corrections.
- **Periods describe history windows.** The current [placeholder](../src/components/detail/stock-detail-screen.tsx) defaults to 15m. The [bars contract](../../specs/005-price-history/contracts/bars.openapi.yaml) supports six named periods. Use those six and default to 1D. The server picks the resolution.
- **Keep rendering isolated.** Use the installed Lightweight Charts 5.4 library in an [Expo DOM component](https://docs.expo.dev/guides/dom-components/). The [series API](https://tradingview.github.io/lightweight-charts/docs/api/interfaces/ISeriesApi) supports incremental updates and corrections. The [time scale API](https://tradingview.github.io/lightweight-charts/docs/api/interfaces/ITimeScaleApi) supports reading and restoring the logical range.

## 1 · Specify

```text
/speckit-specify SPECIFY_FEATURE_DIRECTORY=specs/014-stock-chart

Create one frontend feature, 014 Stock detail candlestick chart, on the existing chart branch. Work from mini-trading-fe. Use its local .specify templates and constitution. Set the frontend .specify/feature.json to this new directory. Leave the backend, application code and prior feature directories untouched during specification.

Read AGENTS.md, docs/data-layer.md, frontend specs 008 through 013 and the current stock detail screen and tests. Read ../specs/00-architecture.md §§6–8, ../specs/005-price-history/contracts/bars.openapi.yaml, ../specs/001-live-quotes/contracts/stream.asyncapi.yaml and ../specs/006-live-bars/{spec.md,quickstart.md,contracts/README.md}. Treat the feature 006 client rules and current contracts as authoritative for live behaviour. Reference these sources without duplicating them.

Write spec.md and checklists/requirements.md. Describe user-visible behaviour, priorities, independent Given/When/Then acceptance tests, measurable success criteria, exclusions and assumptions. Reserve implementation design for the plan. Explicitly supersede feature 013's empty chart requirement and inert period tabs. Preserve its remaining behaviours.

US1 · P1 · See the selected stock's history
Replace only the empty chart area with an interactive candlestick chart on iOS, Android and web. Keep the existing dark frame, height, corners, surrounding spacing, header, star, Today change, stats and back behaviour. Preserve the TradingView attribution. Show readable price and time axes, rising and falling candles, wicks, pan, zoom and crosshair. Horizontal exploration must coexist with vertical page scrolling.

Offer 1D, 1W, 1M, 3M, 1Y and 5Y, initially 1D. Replace the placeholder 5m, 15m, 1H, 4H, 1D and 1W options. Each selection requests that period, at the resolution and over the actual window chosen by the backend. Open at the newest data, showing the selected period rather than previously paged history. Changing periods or symbols cannot show the previous selection's candles, loading state or errors as the new selection. Keep the header price live even while reading history.

US2 · P1 · Explore older data
When a user pans or zooms toward the left edge with fewer than ten earlier candles remaining, fetch one older window automatically. Repeated callbacks for the same approach must not start extra requests. Preserve the candle under the user's eye and the zoom level when prepending. Support repeated deliberate exploration through gaps, weekends and server-shifted pages. End when the server indicates no more history. Initial layout, a live tick or automatic range restoration must never start an endless page load. A failed older request preserves all candles, shows a compact retry affordance and retries the same window only on explicit retry after normal network retries finish.

US3 · P1 · Follow a live stock
Only the focused stock detail requests live candles. Live quotes from the app move the current open minute's provisional price between authoritative minute updates. Never invent trade volume, count or VWAP. A completed minute replaces provisional data completely. A late correction replaces the matching minute, even in the previous bucket, without double counting or moving the viewport. Intraday candles combine minutes. Daily candles follow the running daily candle. Weekly candles combine that week's daily candles. Gaps with no trades remain gaps. The header continues showing the current quote even if the user is reading older bars. Following the newest candle continues at the right edge, but panning back never snaps the chart to now.

US4 · P1 · Recover without losing history
Buffer live events during startup and resynchronization. Recover missed data after reconnect, upstream recovery or returning from the background. Releasing detail must free its subscriptions without removing demand held by other consumers. A rejected candles channel leaves history and the latest price usable. A rejected bid/ask channel cannot break candles or last price. Avoid presenting stale data as live. A history-only symbol remains chartable. No reconnect loops, phantom candles, doubled minutes or cross-symbol updates.

US5 · P2 · Understand loading and failure
Keep the frame stable for first load, valid empty history, retryable initial error, older-page progress/error, renderer failure and temporary live-data loss. Distinguish no history from no older history. If the first window is empty but the server reports older data, offer a Load older action since there are no candles to pan. Expose accessible selected periods, chart summary, status and retry actions without requiring vision or constant announcements on each tick.

Include testable outcomes for a rapid A→B→A switch, a delayed initial response with live data already arriving, a correction with a lower high, repeated edge notifications, an empty terminal page, and a reconnect across a candle boundary. Require one chart per mounted chart view and no per-tick full history replacement. Exclude trading actions, indicators, a volume pane, unrelated visual changes, new routes, direct market-provider connections and backend changes. Stop after specification and checklist validation.
```

## 2 · Plan

```text
/speckit-plan

Plan only frontend specs/014-stock-chart. Check that the resolved feature path points there before writing. Read the accepted spec, .specify/memory/constitution.md, AGENTS.md, docs/data-layer.md and all backend references in the spec. Produce plan.md, research.md, data-model.md, contracts/ for frontend interfaces and source links, and quickstart.md. Include the constitution check before and after design. No production edits at this stage.

Verify the installed package versions in package.json and node_modules. At authoring they are Expo SDK 58, Lightweight Charts 5.4.0, TanStack Query 5 and Zustand 5. Read the installed chart declaration file and these primary sources. Record the decisions and links in research.md.

- https://docs.expo.dev/versions/v58.0.0/ (use the installed major)
- https://docs.expo.dev/llms.txt
- https://docs.expo.dev/guides/dom-components/
- https://tradingview.github.io/lightweight-charts/docs/series-types
- https://tradingview.github.io/lightweight-charts/examples/data/infinite-history
- https://tradingview.github.io/lightweight-charts/docs/api/interfaces/ITimeScaleApi
- https://tradingview.github.io/lightweight-charts/docs/api/interfaces/ISeriesApi
- https://tradingview.github.io/lightweight-charts/docs/#license-and-attribution
- https://github.com/tradingview/lightweight-charts/blob/master/NOTICE

Trace the existing code before proposing changes. Name the exact source and test files to change. Reuse existing parts and keep responsibilities narrow.

1. Detail integration
Inspect src/app/stock/[symbol].tsx, src/app/index.tsx, src/components/detail/stock-detail-screen.tsx and its tests, PeriodTabs, Screen, QuoteScopeBoundary and src/theme/tokens.ts. Keep navigation and focus in the route. Follow the existing useIsFocused pattern and pass a plain focus flag. Replace the hardcoded active subscription with shared focus-aware demand. Keep the chart-area test ID, 292-point space.chartHeight, radius.card, color.chartSurface and border. Clip content inside the frame. Reuse positive, negative, text, muted and border tokens. Use HistoryPeriod for the six real tabs and default 1D. Keep chart work isolated from price-header rerenders. Use the existing page ScrollView and test vertical scrolling against chart pan, pinch, crosshair and web wheel gestures.

2. History remains owned by TanStack Query
Trace src/hooks/history/use-price-history.ts, src/query/history/history-query-options.ts, queryKeys, src/api/history/history-api.ts, decode-bars-page.ts and src/domain/history. Reuse usePriceHistory(symbol, period) and its bars, resolution, isLoading, error, hasOlder, isLoadingOlder, olderError, loadOlder and refetch. Preserve cancellation and fetchNextPage({ cancelRefetch: false }). The existing loadOlder returns void. Avoid treating it as a promise that resolves when the page is applied. Expose only missing metadata or completion signals needed for precise reset, refetch and paging guards.

Initial GET /v1/instruments/{symbol}/bars uses period alone. Older requests use resolution plus an exclusive before in Unix seconds. Reuse getHistoryCursor on the oldest returned page and flattenBars, including newer-page precedence. The backend finds the next available candles across trading gaps. Keep the existing non-progress error. Do not add another infinite query or fetch inside the chart.

Use separate explicit-window query keys including normalized symbol, resolution, from and to for bootstrap and gap repair. Use the injected HistoryApi.getBars with Query cancellation, shared retry policy and no tokens in keys. Windows must have from < to, to no later than now, and at most 2,000 aligned bars. Query owns all REST pages. Keep socket observations separate and derive chart data without mutating Query on every tick or copying its history into Zustand.

3. Channel-aware streaming
Inspect src/streaming/protocol/{messages,decode-server-message}.ts, connection/connection-manager.ts, subscriptions/subscription-manager.ts, quotes/{live-quotes,quote-buffer}.ts, src/runtime/create-app-runtime.ts, src/providers and src/hooks/streaming. Reuse the single authenticated connection. Extend its discriminated messages for optional channels, error.channel and bars.data[] under AsyncAPI 0.3.0. Validate kind minute/daily, normalized symbol, Unix-second time, OHLC, volume, tradeCount, vwap and revised. Share pure validation with historical points where compatible. Keep generated REST types unchanged.

Extend demand tracking to reconcile channel sets per symbol across consumers. Preserve default prices-only list messages, microtask coalescing, removals before additions, batch limits, scope retention and onReady restoration. On focus request prices, quotes and bars for one detail symbol. A period switch must not churn the subscription. On blur release only lost demand. Removing prices implicitly drops quotes. If a row still needs prices, unsubscribe only quotes and bars. Protect handoff between detail symbols. Never open a second socket.

Feature 006 replaces the old 15-symbol behaviour. Prices can be polled by the server and stay usable. A symbol_limit on quotes or bars must not call markFailed on the whole quote. Keep unaffected channels running and retry the refused extra on the next focus, without a hot retry loop. With bars unavailable, retain historical candles and show the latest observed price separately until resynced. Do not turn sampled prices into completed candles. Handle unavailable and upstream status separately. ConnectionManager currently consumes status itself. Design an explicit observer for upstream recovery through the existing connection status source.

4. Joining authoritative bars and provisional prices
Follow ../specs/006-live-bars/quickstart.md §2 exactly. Define pure domain operations and one focused, disposable buffering/coordinating instance per active detail. Put orchestration outside the renderer. Inject the existing clock, frame scheduler, stream source and narrow dependencies. Use the provider runtime for wiring. Keep REST data in Query, socket state in ephemeral buffers or focused vanilla Zustand state and derived results in the chart projection. Preserve every distinct minute and day per symbol. The existing latest-quote-per-symbol map cannot be reused to store candle batches. Merge all accepted samples needed for provisional extremes before frame coalescing. Keep the existing quote row pipeline and its stale asOf checks intact. Publish changed chart bars in one ordered batch at most once per frame.

Begin buffering before requesting history, subscribe on ready and allow history to work if streaming is offline or unavailable. No bars snapshot or subscription acknowledgement exists. If the socket becomes ready later, reconcile the gap. Key work by symbol, period and generation so late results, old callbacks and unmounted consumers cannot win, including A→B→A. Keep live overlays when older pages or background refetches arrive. Bound retained minute data to the active and recent correction buckets. For a correction outside retained full coverage, fetch its affected window before recomputing it.

Use Bar.time in Unix seconds. Convert quote.asOf from milliseconds once. Use asOf for bucketing, never sentAt. Ignore stale/out-of-order quotes, closed minutes, duplicate frames and last-session snapshots as seeds for a new minute. Only provisional open-minute OHLC may be inferred from current prices. The first price sets all four values, later prices change close and extend high/low. Unknown volume, trade count and VWAP stay unknown in a preview and contribute nothing to authoritative totals. A provider minute replaces the preview even if this reduces an extreme. Never sum two versions. Latest received authoritative minute per (symbol, kind, time) wins, including revised=true inserts and replacements. A late history response must not erase newer buffered observations.

For returned 5Min, 30Min or 1Hour resolution, query explicit 1Min history for the active bucket start through now. Use the backend's resolution and bucket alignment. Merge by minute, then recompute each dirty bucket from its constituents. Do not add minute data on top of an already aggregated partial bar. Keep a complete historical bar until sufficient matching coverage exists. Ignore unrelated points from a shifted closed window. Open is earliest, high maximum, low minimum, close latest, volume and tradeCount sums, VWAP volume-weighted with latest VWAP when total volume is zero. Keep empty intervals empty.

At 1Day, replace by the daily event's exact New York midnight key. At 1Week, load explicit 1Day history for the current week and replace today's entry with the running daily event before aggregating. Use the history week key and Monday New York midnight across DST, never device-local midnight or a fixed UTC offset. Use tested timezone-aware calendar operations only for the contract's bucket boundaries. Leave sessions, holidays and period/resolution choice to the backend. Preserve historical-only symbols without guessing asset class from the ticker.

On a socket reconnect, foreground or upstream reconnecting→live, buffer again and request the missing interval including the last held minute, deduplicating simultaneous recovery triggers. Repair daily/weekly data at the appropriate resolution. For gaps too long for one request, use bounded windows or refresh the current period and reseed the active bucket. Avoid repeated shifted-window requests. If recovery fails keep the last good chart and provide retry. On blur/disposal release listeners, pending frames, obsolete requests and retained data.

5. Expo DOM rendering
Use a local default-exported 'use dom' component under src/components/chart with the installed ESM package. No CDN, remote embeds or native project edits. Mount on the client when the container has a real size and guard server rendering. createChart(container, { autoSize: true }) and chart.addSeries(CandlestickSeries, options) are the v5 APIs. Size html, body and the container to fill the existing frame. Show meaningful intraday/date axis labels and a crosshair. Adopt New York exchange labels for stock intraday points without modifying epoch keys and keep backend day/week dates stable. Retain the visible TradingView logo, required notice and working link. Document how to verify attribution on native and web.

Design a typed bridge with serializable ascending unique OHLC points, stable dataset identity and async top-level ready/near-start callbacks. Keep hooks and all network work outside the DOM. Use expo/dom useDOMImperativeHandle for ordered incremental changes. Provide a ready handshake and a sequence/generation guard so an asynchronous setData reset cannot erase a newer update. Buffer until ready and replay the latest merged view after a remount. Use setData for initial/reset, historical prepends or a missing older timestamp. Use series.update for same last timestamp or append, and update(bar, true) only for an existing earlier timestamp. Never resend all history for a tick. Reapply live changes after page replacement. Fit only the new selection's period on first display. Preserve pan and zoom during updates. On disposal unsubscribe the exact listener, cancel callbacks and call chart.remove().

6. Programmatic pagination
Lightweight Charts signals the viewport. The application supplies data. Subscribe to timeScale().subscribeVisibleLogicalRangeChange and inspect series.barsInLogicalRange(range)?.barsBefore < 10. Ignore null/empty states. Support a genuine leftward overscroll when a short series already fits. Gate initial fit, programmatic range changes, inactive views, in-flight work, exhausted history, stale generation and olderError. Gate synchronously before crossing the asynchronous bridge. Re-arm after the older request settles and data is applied, with a new user approach or deliberate continued leftward exploration. Do not use a timer as a race fix. Retry an errored page through the same loadOlder path.

Capture the current viewport immediately before applying the prepend, including fractional logical offsets and an existing time anchor. Restore its position using the actual index change after deduplication, accounting for the library's own anchoring so there is no double shift. Do not use raw page length or fitContent on prepend. Verify that scrolling while waiting for a page preserves the newest user position. Follow live appends only when already at the live edge.

Finish with a dependency diagram, interface and ownership table, bounded failure paths, test strategy and a device quickstart. Record any contract gaps explicitly. Do not add new dependencies unless a verified gap requires them. Stop after planning.
```

## 3 · Tasks

```text
/speckit-tasks

Generate only mini-trading-fe/specs/014-stock-chart/tasks.md from this feature's spec, plan, research, data model, contracts, quickstart and the frontend constitution. Verify the active feature directory. Use the local Spec Kit task format with unique sequential T IDs, exact paths, [US#] labels in story phases and [P] only for independent work on different files. Supply prerequisites, dependency order, parallel opportunities, a testable MVP and an independent checkpoint per story. Map every FR and success criterion to tasks and tests. Do not implement yet.

Tests are mandatory. For each unit, define its contract and deterministic fixtures, write behavioural tests, observe the expected failure, implement the smallest solution, verify in isolation, then integrate. Reuse the project's createTestApplication, platform fakes, QueryClient, manually advanced frames and network block. Use a fake chart/series/time scale and DOM bridge for Jest. Separate real device checks from automated tests. Do not rely on snapshots alone.

Break the work into small, executable tasks covering these dependencies.

1. Baseline and foundations. Verify versions, docs, screen tests, restored feature pointer, generated API check, shared time units, fixtures, clock, scheduler and mock chart calls. Identify assertions tied to the old empty chart, default 15m and old symbol-limit behaviour. Preserve unrelated coverage.

2. US1. Test the period controls and history adapter with all six periods, correct symbol and period-only requests, returned resolution, sorted unique seconds, initial loading, empty, error/retry and rapid period/symbol changes. Test initial dataset ready/reset ordering, dark chart sizing, axes, accessibility and attribution. Implement the Expo DOM candlestick view and minimal screen integration. The first checkpoint is a working historical chart independent of live streaming.

3. US2. Test null range, 10 vs 9 bars before, short series, overscroll, repeated range events before a React render, initial fit, in-flight guard, olderError retry, empty first page with manual Load older, empty terminal page and hasOlder=false. Verify actual returned boundaries, overlap, non-progress, stale requests, zoom preservation and a user pan during loading. Assert the same anchor and fractional logical offset after prepend, with no double adjustment. Implement the bridge and history guards using the existing infinite query.

4. US3 streaming. Add protocol fixture tests and implementation for channels, minute/daily bars, revised events, malformed data, unknown events and channel-specific errors. Test list/detail overlap, focus/blur, detail switching, retained prices, no resubscribe on period change, correct release order, reconnect restoration and one authenticated socket. Verify one channel's refusal leaves the other channels intact.

5. US3 data. Test and implement pure bucketing, bootstrap and merge. Include a 5Min bucket containing two distinct minutes in a single frame, out-of-order arrivals, corrected lower high, missing revised-minute insert, same-time replacement, zero volume, VWAP, empty intervals, authoritative replacement of a preview, a stale snapshot, milliseconds vs seconds, 30Min/1Hour boundaries, daily rollover, Monday and New York DST. Include REST arriving after socket updates and current-week daily seed replacement. Verify no double counting and no partial reconstruction of old buckets.

6. US3 rendering. Test and implement one ordered frame batch, same-time update, append, previous candle correction, missing historical insert, live update during prepend and asynchronous reset, unready/remounted DOM and stale generation rejection. Assert no full data replacement per tick, no chart recreation on a header change, and no forced return to latest when exploring older bars.

7. US4 and US5. Test reconnect and upstream recovery, missed minutes, long gaps, closed windows, offline initial history, unavailable symbol, rejected bars vs rejected quotes, retry on refocus, pending bootstrap cancellation, stale flags and error recovery. Test A→B→A, StrictMode remount, cleanup of listeners/requests/frames/chart, continued header and watchlist behaviour and accessible independent retry states.

8. Final checks. Include an end-to-end test with fake REST and socket transports and a deterministic renderer spy. Include a manual iOS, Android and web matrix covering nested vertical scroll, pinch, wheel, crosshair, rotation/resize, attribution, viewport stability, background, refocus and navigation. Include updates to docs/data-layer.md and feature 013's superseded requirements. Record gate commands and expected evidence. Never require a live provider account for automated tests. Stop after generating and validating the task list.
```

## 4 · Implement

```text
/speckit-implement

Implement only frontend feature specs/014-stock-chart, using its approved spec.md, plan.md, tasks.md and supporting artifacts. Verify the resolved feature directory before edits. Respect the frontend constitution and AGENTS.md. Work on the existing branch, preserve unrelated changes, leave ../specs and backend-service untouched, and do not commit or push. Read the installed Expo major, versioned reference, Expo documentation index and DOM component guide before touching platform APIs. Check chart APIs against the installed Lightweight Charts v5 declarations and the official documentation in research.md.

Execute tasks in dependency order. For each unit first write and run the failing behavioural test, then implement, run the focused suite and integrate. Mark tasks complete only after verification. Respect checklist gates and report unresolved contract conflicts. Do not silence failing tests, weaken type safety, edit generated DTOs, create module-level runtime instances or introduce a second network pipeline.

Deliver the first working vertical slice with the six supported periods and historical candles inside the existing chart-area. Then complete stable older-history loading, focus-aware streaming, provisional quotes, authoritative bars, corrections, recovery and lifecycle cleanup. Use the current history hook and query options. Keep the existing page and trading features intact. Update old assumptions in tests and affected frontend specifications in the same change.

Before marking the feature complete, demonstrate the following with deterministic evidence.

- An initial 1D chart, all six tab requests and a rapid change of selection produce only matching candles.
- Moving near the left boundary generates one older request. Repeated notifications, a slow page, an overlapping page and a terminal page preserve anchor and zoom. An older-page error keeps the last chart visible and retry targets the failed window.
- A live quote changes only a provisional open minute. A completed bar replaces it. A late correction changes the correct candle without double counting. Distinct bars in one frame survive. A daily event and a weekly rollup match the backend client rules.
- Under delayed history, reconnect and foreground recovery, live data survives reconciliation and missed intervals are restored without a request loop. A refused bars channel retains prices and history. A refused quotes channel retains prices and bars.
- Price updates do not rebuild the DOM chart, resend full history, trigger REST per tick or move a user reading older data. The same socket serves list and detail. Blur, unmount and repeated mounts leave no stale channel, chart, listener or frame.

Run npm run check:api, npm run typecheck, npm run lint and npm test -- --runInBand. If Watchman cannot initialize, rerun npm test -- --runInBand --watchman=false and verify actual suite and test counts. Exercise the real chart on available iOS, Android and web targets using the quickstart. Use fixtures where a live feed is unavailable. Do not open a separate provider stream. Report inaccessible targets, web origin/CORS limitations or missing permissions explicitly. Keep unverified manual checks open.

Update docs/data-layer.md with the actual hook interfaces, focus ownership, pagination trigger, fallback states and live merge behaviour. Cross-reference feature 014 from superseded frontend requirements. Report changed files, why each change was needed, verification results, native DOM bridge and gesture gotchas, limits and remaining checks. Stop for owner review.
```
