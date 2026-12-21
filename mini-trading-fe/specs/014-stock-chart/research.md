# Research: Interactive Stock Detail Candlestick Chart

Facts marked *installed* were read from `package.json` and the packages on disk. Facts marked *backend* were read from the referenced contracts and feature 006 client rules.

## R1. Host the chart in an Expo DOM component

- *Installed*: Expo `~58.1.4`. SDK 58 docs: https://docs.expo.dev/versions/v58.0.0/. DOM guide: https://docs.expo.dev/guides/dom-components/. `llms.txt` lists that guide. SDK 56+ uses `@expo/dom-webview` by default; this repo already has `react-dom`, `react-native-web` and Expo Router, so no extra DOM install is required.
- *Installed*: `lightweight-charts` `5.4.0`, ESM, typings in `dist/typings.d.ts`. `createChart(container, options)`, `chart.addSeries(CandlestickSeries, options)`, `autoSize`, `series.setData`, `series.update(bar, historicalUpdate?)`, `series.barsInLogicalRange`, `timeScale().subscribeVisibleLogicalRangeChange`, `fitContent` and `layout.attributionLogo` are all present.
- **Decision**: one local `'use dom'` file under `src/components/chart/`. Import the bundled package. No CDN, no remote widget, no native project edits.
- **Rationale**: Lightweight Charts needs a DOM canvas. Expo DOM components run that on iOS, Android and web. On web they render as a normal component.
- **Alternatives considered**: a handwritten `react-native-webview` HTML page (duplicates the DOM bridge); a native chart library (not the architecture choice); loading the standalone CDN build (forbidden).
- Web `app.json` uses `output: "server"`. The DOM file must not call `createChart` until `window` exists and the container has a non-zero size.

## R2. Keep the v5 series API, not the v4 one

- *Installed typings*: `addSeries(CandlestickSeries, options)` is the v5 call. `update(bar, true)` may replace an existing earlier bar. `setData` replaces the whole series and requires ascending unique times.
- **Decision**: `setData` for first paint, period replacement and a missing historical insert. `update` for the latest bar or a new last bar. `update(bar, true)` for a correction of an earlier existing bar.
- **Rationale**: sending the full history on every tick would hitch the WebView bridge and reset interaction.
- The requested docs URL `https://tradingview.github.io/lightweight-charts/docs/` returned 404. The live docs home is https://tradingview.github.io/lightweight-charts/. Series, infinite-history, `ISeriesApi` and `ITimeScaleApi` pages were read, then checked against the installed 5.4.0 declarations.

## R3. Attribution stays on

- *Installed*: `layout.attributionLogo` defaults to `true`. The README and typings require the NOTICE attribution and a link to https://www.tradingview.com/. The logo satisfies the link requirement. NOTICE text: `TradingView Lightweight Charts™ Copyright (c) 2025 TradingView, Inc. https://www.tradingview.com/`
- **Decision**: leave the logo enabled, keep a visible notice and a working link on the detail chart, and verify both on native and web.
- **Alternatives considered**: hiding the logo (would still need another visible link and the notice).

## R4. Reuse the existing history query

- *Installed*: `usePriceHistory` already loads a period, pages using the oldest returned start as the exclusive `before` cursor, merges with `flattenBars`, cancels on symbol/period change, and calls `fetchNextPage({ cancelRefetch: false })`. `loadOlder()` returns `void`.
- **Decision**: keep that infinite query as the only period/older-history pipeline. Do not add a second infinite query. Do not fetch history inside the DOM component.
- Expose extra metadata only if a missing signal blocks the chart: the oldest returned page window, and a completion identity for the current dataset (`bars` reference plus `isLoadingOlder` / `olderError`). Do not treat `loadOlder()` as a promise.
- **Rationale**: feature 010 already owns paging, overlap and non-progress protection.

## R5. Explicit windows use separate Query keys

- *Backend*: `GET /v1/instruments/{symbol}/bars` accepts either `period` or `resolution`+`from`+`to`. `1Min` is allowed only on explicit windows. A window may hold at most 2,000 bars. `to` may be at most 60 seconds in the future.
- **Decision**: add `queryKeys.barWindow(symbol, resolution, from, to)` and `historyWindowQueryOptions`. Use them for current-bucket `1Min` bootstrap, current-week `1Day` bootstrap, correction repair and reconnect repair. Reuse `HistoryApi.getBars`, the shared retry policy and Query cancellation. Never put tokens in a key.
- Bound every window: `from < to`, `to` not after now, aligned length ≤ 2,000 bars. If a recovery gap is longer, split into bounded windows or reseed the current period.
- **Alternatives considered**: putting bootstrap pages into the period infinite query (mixes two request modes and cache identities).

## R6. Channel-aware subscriptions on the existing socket

- *Installed*: protocol messages have no `channels`. `bars` is currently ignored as an unknown type. `symbol_limit` currently marks the whole quote failed. Detail subscribes to prices for as long as it is mounted.
- *Backend*: AsyncAPI 0.3.0 adds optional `channels`: `prices` (default), `quotes`, `bars`. `bars` messages carry minute or daily candles. `symbol_limit` names `channel: "quotes" | "bars"`. Prices are never refused. Unsubscribing prices also drops quotes. Detail costs 5 of 30 shared upstream subscriptions.
- **Decision**: extend the existing protocol, decoder, subscription manager and live-quotes join. Keep one connection manager and the current auth path. List rows stay prices-only. Focused detail asks for `prices`, `quotes` and `bars` for one symbol. Period changes do not resubscribe.
- A quotes or bars refusal must not call `markFailed` on the symbol. Retry the refused optional channel on the next focus, not in a loop.
- **Rationale**: feature 006 replaced the old 15-symbol behaviour. The current manager is prices-only and would drop candles or fail the header.

## R7. Observe upstream recovery from the connection store

- *Installed*: `ConnectionManager` writes `status` into the connection store and does not forward it as a market message.
- **Decision**: the chart coordinator watches the existing connection store for `upstream: reconnecting → live`, and watches app foreground through the existing lifecycle. Do not add a second status channel.
- **Rationale**: feature 006 says minutes that ended during an outage are not replayed; the app must reload them.

## R8. Pure candle domain, provisional data kept separate

- *Backend*: feature 006 quickstart §2 is authoritative. Quotes move only the open minute. Authoritative minutes replace provisional ones. Intraday candles combine minutes. Daily uses the daily event. Weekly combines daily candles. Gaps stay gaps.
- **Decision**: add pure functions under `src/domain/chart/`. Convert `quote.asOf` from milliseconds to seconds once. Key authoritative candles by symbol, kind and time. Latest received version wins, including `revised: true`. Never sum two versions of the same minute.
- Represent a provisional minute without invented `volume`, `tradeCount` or `vwap`. Chart points sent to the renderer are OHLC plus time; volume is unused because a volume pane is out of scope.
- Time zone: daily keys are the backend's New York midnight. Weekly keys are Monday New York midnight, including DST. Use tested `America/New_York` calendar helpers only for those bucket boundaries. Do not reconstruct sessions, holidays or period resolution.
- **Alternatives considered**: stuffing provisional prices into `Bar` with zero volume (fabricates fields the spec forbids).

## R9. One disposable coordinator per focused detail

- **Decision**: `createChartCoordinator` with injected clock, frame scheduler, connection listener, history window fetcher, and channel demand. It buffers live events, merges them with Query history, and publishes one ordered chart batch per animation frame.
- REST pages stay in Query. Live minutes and daily events stay in the coordinator's bounded maps. Derived chart points are not written back into Query on each tick and are not copied into the live-quote Zustand store.
- Generation id = symbol + period + increment. Late history, stale DOM callbacks and A→B→A cannot win.
- Begin buffering before history returns. History still loads if the socket is down.
- The existing quote buffer keeps only the latest quote per symbol. The coordinator must fold every accepted quote for the active symbol into the provisional minute *before* that collapse, otherwise intra-frame highs and lows are lost. The header quote pipeline stays unchanged.
- **Alternatives considered**: merging inside React render (violates efficient updates); storing candles in the quote buffer (that buffer is latest-only).

## R10. Infinite history is an application trigger

- *Library*: the infinite-history example loads more when `logicalRange.from < 10`. `barsInLogicalRange` is the supported way to count bars before the visible range. `barsBefore` can be negative when the first bar is already inside the range, which is the short-series / overscroll case.
- **Decision**: trigger existing `loadOlder` when `barsBefore < 10`, including a deliberate leftward overscroll on a short series. Guard synchronously: null range, empty data, inactive screen, initial fit, programmatic restore, in-flight request, `hasOlder=false`, `olderError`, stale generation. Rearm only after the new dataset is applied and the user continues exploring. Do not use a timer as a race fix.
- Capture the visible logical range and a real candle timestamp immediately before prepend. After merge, restore by the actual index change of that timestamp, including the fractional offset. Do not shift by raw page length. Account for the library's own anchoring so the range is not adjusted twice. Do not `fitContent` on prepend.
- **Rationale**: `loadOlder` already serializes requests; the missing work is the trigger, the guard and viewport preservation.

## R11. Detail screen integration

- *Installed*: `src/app/index.tsx` already passes `useIsFocused()` as a plain flag. The detail route does not. `StockDetailScreen` defaults to inert `15m` and an empty `chart-area`. `Screen` wraps a vertical `ScrollView`.
- **Decision**: the detail route passes `isFocused`. The screen keeps header, stats, `PeriodTabs`, `QuoteScopeBoundary` and tokens. Periods become `HistoryPeriod` values, default `1D`. Chart work lives in a child so header quote renders do not rebuild the chart.
- Preserve `testID="chart-area"`, `space.chartHeight` 292, `radius.card`, `color.chartSurface` and the existing border. Candle colours use `color.positive` and `color.negative`.
- DOM `dom={{ scrollEnabled: false }}` so the parent page can still scroll vertically. Chart pan, pinch, crosshair, web wheel and pointer stay inside the frame.
- Axis labels: intraday times in `America/New_York`; daily and weekly labels keep the backend dates. Underlying Unix-second keys do not change.

## R12. Tests stay on the existing harness

- **Decision**: unit-test domain functions with fixed clocks. Test protocol, subscriptions, coordinator and history windows with the fake backend, fake sockets, manual frames and isolated Query clients. Test the renderer with a fake chart/series/time scale and a mock DOM bridge. Keep one integration path through `createTestApplication`. Manual checks stay on a device matrix.
- Automated tests never need a live provider. Web remains limited by missing CORS and `ALLOWED_ORIGINS`, as `docs/data-layer.md` already records.

## Contract gaps

- Feature 009 and `docs/data-layer.md` still describe the old 15-symbol / prices-only world. Implementation must update those frontend notes; this plan does not change backend contracts.
- `usePriceHistory` exposes `oldestFrom` and `isFetching` to coordinate scrolling with active refreshes.
- Live `Bar.volume` is an integer in AsyncAPI; history volume may be fractional for crypto. History-only symbols remain chartable from REST and never receive live candles.

## Found while implementing

- **The WebView.** Expo's default `@expo/dom-webview` 58.0.2 logs an uncaught `Unable to find the 'DomWebView' view` on every opening (3 of 3 on an iPhone 17 Pro simulator): Expo's wrapper sends the props before the native view exists. They are sent again later, so nothing is lost, but a red error shows in development. **Decision**: `useExpoDOMWebView: false`, which uses the already installed `react-native-webview`. This replaces the default named in R1.
- **A WebView's page is white**, which showed as a thin line under the chart. The page gets the chart's colour, inside a WebView only.
- **`olderKey` can overtake its candles**, and one gesture then loaded two older pages in Chrome. See `firstTime` in [contracts/chart.md](./contracts/chart.md).
- **Weeks need no time zone.** A day is keyed by New York midnight, which is the same date in UTC, and clocks change on Sundays, between two trading weeks. This replaces the calendar helpers in R8.
- **Two Jest projects.** The React Native preset can't run with a DOM, so the two renderer suites run with `jest-expo/web`.
- **A minute that only a midpoint moved** (`basis: "quote"`) isn't drawn, because nothing was traded in it.
