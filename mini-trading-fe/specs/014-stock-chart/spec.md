# Feature Specification: Interactive Stock Detail Candlestick Chart

**Feature Branch**: `0013-tv-lightweight-charting` (kept; the spec directory is independent of the branch)

**Created**: 2026-12-20

**Status**: Draft

**Input**: User description: "Feature 014 — Interactive stock detail candlestick chart. Replace the existing stock detail chart placeholder with an interactive TradingView Lightweight Charts candlestick chart. Keep the existing feature branch. Create the frontend specification under specs/014-stock-chart and update the frontend Spec Kit feature pointer accordingly. The backend owns all transport contracts and market-data decisions. This feature supersedes the empty chart and inert period tabs requirements in feature 013. Preserve its remaining requirements."

## Scope

Replace the empty chart on the stock detail page with an interactive candlestick chart of actual backend history, selectable historical periods, older-history loading, live candle updates, recovery after interruption, and distinct chart states.

The backend owns transport contracts and market-data decisions. This specification references those sources and does not copy them:

- Architecture: [`../specs/00-architecture.md`](../../../specs/00-architecture.md) §§6–8
- History contract: [`../specs/005-price-history/contracts/bars.openapi.yaml`](../../../specs/005-price-history/contracts/bars.openapi.yaml)
- Live stream contract: [`../specs/001-live-quotes/contracts/stream.asyncapi.yaml`](../../../specs/001-live-quotes/contracts/stream.asyncapi.yaml) (0.3.0)
- Live candles and client merge rules: [`../specs/006-live-bars/spec.md`](../../../specs/006-live-bars/spec.md), [`../specs/006-live-bars/quickstart.md`](../../../specs/006-live-bars/quickstart.md) §2, [`../specs/006-live-bars/contracts/README.md`](../../../specs/006-live-bars/contracts/README.md)

Frontend history retrieval already exists in feature 010. This feature consumes that history on the detail page; it does not add a second history pipeline.

### Superseded feature 013 requirements

Feature 013 left the chart empty and made period tabs inert. This feature replaces those two cuts:

| Feature 013 | This feature |
|---|---|
| Chart frame is an empty container (`FR-004`, Scope) | The same frame shows an interactive candlestick chart of backend history |
| Tabs `5m 15m 1H 4H 1D 1W`, default `15m`, with no effect (`US3`) | Tabs `1D 1W 1M 3M 1Y 5Y`, default `1D`, each requesting that period's history |

### Preserved feature 013 requirements

Everything else on the detail page stays:

- Opening a symbol from Trade, back navigation, and the unknown-symbol screen
- Live header price, Today change, and dashes when no quote has arrived
- Watchlist star in the header
- Stats card: Open, Day high, Day low, Prev. close, Volume, Market cap, with `–` where the backend has no value
- Frame size, border, background, rounded corners, and surrounding layout
- No Buy or Sell controls
- Numbers come from the backend; nothing is invented
- The screen reads data through the existing data-layer hooks; navigation stays outside the detail component

## User Scenarios & Testing *(mandatory)*

### User Story 1 - View historical candlesticks (Priority: P1)

A person opens a stock detail page and sees that stock's historical candlestick chart, so they can understand its price movement.

**Why this priority**: Without a real chart, the detail page cannot show price history. This is the first visible replacement of the empty frame.

**Independent Test**: Open a detail page with fake history for the default period and no live candles. The existing chart frame shows rising and falling candles with wicks, readable axes, and the required attribution. No fabricated prices appear.

**Acceptance Scenarios**:

1. **Given** a valid stock detail page, **When** the default period's history loads, **Then** the empty placeholder is replaced by candlesticks drawn from that history inside the existing chart frame.
2. **Given** the chart is shown, **When** the page is inspected, **Then** the frame keeps its current size, border, background and rounded corners, and the surrounding detail layout is unchanged.
3. **Given** history that includes both up and down bars, **When** the chart is drawn, **Then** rising and falling candlesticks are visually distinct and each candle shows its wick.
4. **Given** a loaded chart, **When** the person looks at the frame, **Then** price and time axes are readable.
5. **Given** a loaded chart, **When** the person pans, zooms, or inspects a candle, **Then** horizontal scrolling, zoom and crosshair interaction work.
6. **Given** the detail page on iOS, Android or web, **When** history loads, **Then** the same chart behaviour is available on that platform.
7. **Given** a rendered chart, **When** the frame is inspected, **Then** the TradingView attribution, required notice and working link remain visible.
8. **Given** backend history, **When** the chart is drawn, **Then** every candle uses a backend bar. The chart shows no fabricated candles and no placeholder prices.
9. **Given** the page is scrolled vertically, **When** the person explores the chart horizontally, **Then** chart pan, zoom and crosshair coexist with vertical page scrolling.

---

### User Story 2 - Select a historical period (Priority: P1)

A person can select how much history to examine: 1D, 1W, 1M, 3M, 1Y or 5Y. The page opens on 1D.

**Why this priority**: A chart without a period control cannot answer "what happened today" versus "what happened over five years". Feature 013's inert tabs must become real.

**Independent Test**: Select each of the six periods with fake history. Each selection requests that period, the backend's resolution and window are used, and a late response for a previous selection never replaces the current one. The live header keeps updating.

**Acceptance Scenarios**:

1. **Given** a newly opened detail page, **When** the period tabs appear, **Then** the options are 1D, 1W, 1M, 3M, 1Y and 5Y, and 1D is selected.
2. **Given** any of the six periods, **When** it is selected, **Then** the app requests that period's history. The backend chooses the resolution and trading window.
3. **Given** a period's history has loaded, **When** the chart first appears, **Then** it shows that selected period, starting at the newest data of that window.
4. **Given** history for a period is already cached, **When** the person returns to that period, **Then** the cached history may be reused.
5. **Given** the person switches period or symbol quickly, **When** a late response for the previous selection arrives, **Then** it cannot overwrite the current selection's candles, loading state or error.
6. **Given** the header is showing a live price, **When** the person changes period, **Then** the header continues to follow live prices.
7. **Given** the detail page already holds the live connection, **When** the person changes period, **Then** no additional live connection is opened.

---

### User Story 3 - Load older chart history (Priority: P1)

A person scrolling backwards sees older candles load automatically, so they can keep exploring historical data.

**Why this priority**: A period shows only the newest window. Without older loading, the person cannot examine earlier movement.

**Independent Test**: Pan toward the left edge of a loaded chart. One older window is requested, the visible candles and zoom stay put after prepend, and history stops when the backend reports no more. A failed older request keeps the loaded chart and offers retry.

**Acceptance Scenarios**:

1. **Given** a loaded chart with older history available, **When** fewer than ten loaded candles remain before the left side of the visible chart, **Then** one older-window request is made.
2. **Given** an older request is already in flight, **When** the left-edge condition is reported again, **Then** no second older request starts.
3. **Given** older candles arrive, **When** they are inserted, **Then** the candles the person was viewing and the zoom level stay the same.
4. **Given** the backend returned a window, including one moved by a weekend, holiday or closed session, **When** older history is requested, **Then** the next request continues from the actual window the backend returned.
5. **Given** an older page overlaps already loaded candles, **When** it is applied, **Then** each time appears once and no duplicate request is made for the same window.
6. **Given** the oldest loaded page reports `hasMore=false`, **When** the person continues toward the left edge, **Then** no further older request is made.
7. **Given** an older request fails, **When** the failure is shown, **Then** the loaded chart stays visible and an explicit retry is offered.
8. **Given** the chart is initializing, resizing, replacing history, or restoring the viewport, **When** those automatic changes occur, **Then** they do not start an automatic pagination loop.
9. **Given** the initial dataset contains fewer candles than fit on the screen, **When** the person deliberately scrolls backward, **Then** older history can still be requested.
10. **Given** the first window is empty and the backend reports that older history is available, **When** the empty state is shown, **Then** a Load older action is offered, because there are no candles to pan.

---

### User Story 4 - Follow live stock movement (Priority: P1)

A person viewing a stock sees the latest candle reflect incoming price movement without refreshing the page.

**Why this priority**: A historical chart that freezes at open is misleading while the stock is trading. Live following is the reason the detail page holds a live connection.

**Independent Test**: After history loads, deliver live prices and candles. The latest candle updates without a page refresh, a completed minute replaces a provisional minute, and a correction of an earlier candle uses its original time. The viewport stays put when the person is reading older data.

**Acceptance Scenarios**:

1. **Given** the stock detail page is focused, **When** live data is requested, **Then** the existing authenticated live connection is used, and prices, quotes and bars are subscribed for that symbol.
2. **Given** a detail page is focused, **When** candles are requested, **Then** candles are subscribed for at most one detail symbol at a time.
3. **Given** history is still loading, **When** live events arrive, **Then** those events are buffered and later applied to the loaded history.
4. **Given** the current minute is still open, **When** a live price arrives, **Then** that provisional minute's open, high, low and close follow the price, while actual trade volume, trade count and VWAP stay unchanged.
5. **Given** a provisional minute is showing, **When** the authoritative minute candle arrives, **Then** it replaces the provisional data completely.
6. **Given** the chart resolution is longer than one minute, **When** minute candles arrive, **Then** they are combined into the current intraday candle using the feature 006 client rules.
7. **Given** the chart resolution is daily, **When** a running daily candle arrives, **Then** today's candle follows that daily candle.
8. **Given** the chart resolution is weekly, **When** daily candles for the current week are known, **Then** the weekly candle combines those daily candles.
9. **Given** a minute or interval with no trades, **When** the chart is drawn, **Then** that gap remains a gap. No candle is invented.
10. **Given** a correction for an earlier candle, **When** it arrives, **Then** it is applied at that candle's original timestamp, including when the correction lowers a previous high.
11. **Given** two versions of the same minute, **When** both have been received, **Then** they are never added together.
12. **Given** several distinct candles arrive together, **When** they are applied, **Then** every distinct candle is preserved.
13. **Given** many live updates before the next display refresh, **When** the chart redraws, **Then** it updates at most once per animation frame.
14. **Given** the person is examining older data, **When** a new candle arrives, **Then** the viewport stays where the person left it.
15. **Given** the person is at the live edge, **When** a new candle arrives, **Then** the chart continues to follow the newest candle.

---

### User Story 5 - Recover from interrupted live data (Priority: P1)

A person can keep the historical data they were viewing after losing connectivity, and the chart recovers missed live candles.

**Why this priority**: Mobile connections drop. Losing the loaded chart, or silently showing stale candles as live, would make the detail page untrustworthy.

**Independent Test**: Interrupt the live connection across a candle boundary, then restore it. The last successful history remains, missed candles are restored, and a refused optional channel leaves the other channels usable.

**Acceptance Scenarios**:

1. **Given** history has loaded, **When** live data is interrupted, **Then** the last successfully loaded history remains on the chart.
2. **Given** live chart data is unavailable or stale, **When** the person looks at the page, **Then** that condition is indicated. Stale data is not presented as live.
3. **Given** the connection returns, or the app returns to the foreground, **When** recovery runs, **Then** missed candles are restored.
4. **Given** live events were buffered during the interruption, **When** newly fetched history arrives, **Then** the buffered data is reconciled with that history.
5. **Given** the detail page loses focus or unmounts, **When** that happens, **Then** its chart subscriptions are released.
6. **Given** another consumer still needs a symbol's prices, **When** detail releases its extra channels, **Then** the subscriptions required by that other consumer remain.
7. **Given** a bars subscription is rejected, **When** the page continues, **Then** prices and history remain usable.
8. **Given** a quotes subscription is rejected, **When** the page continues, **Then** prices and bars remain usable.
9. **Given** an optional channel was rejected, **When** the detail page is focused again, **Then** that channel is retried.
10. **Given** a history-only instrument with no live prices or candles, **When** its detail page opens, **Then** the historical chart still loads.

---

### User Story 6 - Understand chart states (Priority: P2)

A person can tell whether the chart is loading, empty, failed, paging, live-interrupted, or unable to draw, without the frame changing size.

**Why this priority**: The chart is useful only if failure and emptiness are distinguishable. This can follow the working chart, but the states must be specified now so they are not left implicit.

**Independent Test**: Drive each listed state independently. The frame keeps its dimensions, the matching status or retry is shown, and period selection, chart description, status and retry remain accessible.

**Acceptance Scenarios**:

1. **Given** history has not arrived yet, **When** the page opens, **Then** the chart frame shows initial loading and keeps its dimensions.
2. **Given** history arrives with candles, **When** loading finishes, **Then** the successful chart is shown in the same frame.
3. **Given** history arrives with no candles and no older history, **When** loading finishes, **Then** an empty-history state is shown, distinct from "no additional history".
4. **Given** the initial history request fails, **When** the error is shown, **Then** a retry is offered and the frame keeps its dimensions.
5. **Given** older history is loading, **When** the person looks at the chart, **Then** a loading-older indication is shown without removing the loaded candles.
6. **Given** an older request fails, **When** the error is shown, **Then** a retry is offered and the loaded chart stays.
7. **Given** the oldest page reports no more history, **When** the person reaches the left edge, **Then** a no-additional-history state is available and no retry loop starts.
8. **Given** the live connection is interrupted, **When** the chart is still showing history, **Then** live interruption is indicated separately from a history error.
9. **Given** the live candle channel is unavailable, **When** history and the latest price are still usable, **Then** that unavailability is indicated separately.
10. **Given** the chart renderer cannot start, **When** the page is shown, **Then** a renderer-failure state appears inside the same frame.
11. **Given** any of these states, **When** assistive technology is used, **Then** period selection, a chart description, status information and retry actions are available.

---

### Edge Cases

- A rapid change from symbol A to B and back to A must show only A's current history, never B's candles, loading state or error.
- A live quote that arrives before history completes must be buffered and applied after history loads; it must not invent a full historical series.
- An incoming quote must not change volume, trade count or VWAP of a provisional minute.
- A completed minute replaces the provisional minute even when that replacement lowers a high or raises a low.
- A correction of an earlier candle uses that candle's original timestamp and does not move the viewport.
- Several distinct candles in one live batch must all appear; only two versions of the same minute collapse to the latest.
- An overlapping older page must not duplicate candles.
- A window the backend moved for a weekend, holiday or closed session must be used as returned.
- Repeated left-edge notifications for the same approach must not start extra older requests.
- An empty older page that still reports more history is not the end of history. An empty terminal page that reports `hasMore=false` is the end.
- A first window that is empty while older history remains needs a Load older action.
- A short initial series that already fits on screen must still allow deliberate backward exploration.
- Initialization, resize, history replacement and viewport restoration must not paginate automatically in a loop.
- Network interruption across a candle boundary must keep history and later restore the missed candles.
- Leaving and returning to the detail page must release and restore chart subscriptions without opening a second live connection.
- A rejected bars channel must leave prices and history usable. A rejected quotes channel must leave prices and bars usable.
- A history-only instrument remains chartable even when live prices and candles never arrive.
- Remounting the chart must not leave a previous chart, listener or pending update behind.
- Changing period must not interrupt the live header or open another live connection.
- Cached history may be shown for a period already loaded; a late response for a previous selection still cannot win.
- The chart must not invent candles for minutes or intervals with no trades.
- Vertical page scrolling must remain possible while the chart handles horizontal exploration.

## Requirements *(mandatory)*

### Functional Requirements

**Chart display**

- **FR-001**: The detail page MUST replace the empty chart placeholder with an interactive candlestick chart.
- **FR-002**: The chart MUST keep the existing frame's size, border, background and rounded corners, and MUST preserve the surrounding detail screen layout.
- **FR-003**: The chart MUST display rising and falling candlesticks with visible wicks, and readable price and time axes.
- **FR-004**: Users MUST be able to scroll the chart horizontally, zoom, and inspect candles with a crosshair.
- **FR-005**: The chart MUST work on iOS, Android and web.
- **FR-006**: The chart MUST preserve TradingView attribution and the required link and notice.
- **FR-007**: The chart MUST use actual backend history and MUST NOT display fabricated candles or placeholder prices.
- **FR-008**: Horizontal chart exploration MUST coexist with vertical scrolling of the detail page.

**Periods**

- **FR-009**: The period options MUST be 1D, 1W, 1M, 3M, 1Y and 5Y. The default selection MUST be 1D.
- **FR-010**: Selecting a period MUST request the corresponding backend history. The backend MUST remain the authority for resolution and trading window.
- **FR-011**: The chart MUST initially show the selected period, starting at that window's newest data.
- **FR-012**: Existing cached history MAY be reused for a period already loaded.
- **FR-013**: A late response for a previous symbol or period MUST NOT overwrite the current selection.
- **FR-014**: Changing period MUST NOT interrupt the live stock header and MUST NOT create another live connection.

**Older history**

- **FR-015**: The chart MUST request older history when fewer than ten loaded candles remain before the left side of the visible chart.
- **FR-016**: At most one older-window request MUST run at a time. Duplicate candles and duplicate requests MUST be prevented. A scroll during a background refresh queues one older page for the active selection.
- **FR-017**: Inserting older data MUST preserve the visible candles and zoom.
- **FR-018**: Older requests MUST continue from the actual window returned by the backend, including windows moved by weekends, holidays and closed sessions.
- **FR-019**: Older loading MUST stop when the backend reports `hasMore=false`. Show the end message only when examining the oldest candle. Hide it on leaving the edge and during refresh or errors.
- **FR-020**: A failed older request MUST preserve the loaded chart and MUST offer an explicit retry.
- **FR-021**: Initialization, resize, history replacement and viewport restoration MUST NOT start automatic pagination loops.
- **FR-022**: Deliberate backward scrolling MUST still be able to request older history when the initial dataset contains fewer candles than fit on the screen.
- **FR-023**: If the first window is empty but older history is available, the page MUST provide a Load older action.

**Live candles**

- **FR-024**: Live chart data MUST use the existing authenticated live connection. The detail page MUST NOT open a second connection.
- **FR-025**: While stock detail is focused, the page MUST subscribe to prices, quotes and bars. Candles MUST be subscribed for at most one detail symbol at a time.
- **FR-026**: Live events that arrive while historical data is loading MUST be buffered and later applied.
- **FR-027**: Incoming prices MUST update only the provisional open minute. Actual trade volume, trade count and VWAP MUST be preserved.
- **FR-028**: An authoritative minute MUST replace provisional data for that minute.
- **FR-029**: Minute candles MUST be aggregated for intraday resolutions. Daily resolution MUST use running daily candles. Weekly resolution MUST combine daily candles. These combinations MUST follow the feature 006 client rules in [`../specs/006-live-bars/quickstart.md`](../../../specs/006-live-bars/quickstart.md) §2.
- **FR-030**: Intervals with no trades MUST remain gaps.
- **FR-031**: A corrected candle MUST be applied at its original timestamp. Two versions of the same minute MUST never be double counted. Every distinct incoming candle MUST be preserved.
- **FR-032**: The rendered chart MUST update at most once per animation frame.
- **FR-033**: The viewport MUST stay stable when the person is examining older data, and MUST continue following new candles when the person is at the live edge.
- **FR-034**: Live merge, subscription and recovery behaviour MUST follow the backend feature 006 client rules. The frontend MUST NOT invent a competing rule for sessions, resolutions or candle values.

**Recovery**

- **FR-035**: After a live interruption, the last successfully loaded history MUST remain.
- **FR-036**: The page MUST indicate when live chart data is unavailable or stale, and MUST NOT present stale data as live.
- **FR-037**: Missed candles MUST be restored after reconnect and foreground recovery. Buffered live data MUST be reconciled with newly fetched history.
- **FR-038**: Chart subscriptions MUST be released when detail loses focus or unmounts. Subscriptions required by other consumers MUST be preserved.
- **FR-039**: A rejected bars subscription MUST leave prices and history usable. A rejected quotes subscription MUST leave prices and bars usable. Rejected optional channels MUST be retried on the next focus.
- **FR-040**: History-only instruments MUST remain chartable.

**States and accessibility**

- **FR-041**: The chart MUST support these independent states: initial loading; successful history; empty history; initial history error and retry; loading older history; older history error and retry; no additional history; live connection interruption; live candle channel unavailable; renderer initialization failure.
- **FR-042**: The chart frame MUST keep its dimensions in every state.
- **FR-043**: Period selection, chart description, status information and retry actions MUST be accessible.
- **FR-044**: Empty history MUST be distinguishable from no additional history.

**Preserved detail behaviour**

- **FR-045**: Feature 013 behaviours that this feature does not supersede MUST remain: live header, Today change, watchlist star, stats card, back navigation, unknown-symbol screen, no Buy or Sell controls, no invented values, and screen data read through the existing data-layer hooks.

### Key Entities

- **Historical period**: One of 1D, 1W, 1M, 3M, 1Y, 5Y. The backend chooses the matching resolution and window.
- **Candle**: One backend bar or live candle: start time, open, high, low, close, volume, trade count and VWAP. A live candle is minute or daily.
- **History window**: The actual `[from, to)` interval the backend used, which may differ from the requested interval, plus whether older history remains.
- **Provisional minute**: The currently open minute, whose prices may follow live quotes until the authoritative minute arrives. Volume, trade count and VWAP stay unknown or unchanged until that minute arrives.
- **Chart viewport**: The candles and zoom the person is currently examining, including whether they are at the live edge.
- **Chart state**: One of the independent loading, success, empty, error, paging, live-interruption, channel-unavailable or renderer-failure conditions.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On first open, a person sees the default 1D candlestick chart of backend history inside the existing frame, with no fabricated candles.
- **SC-002**: Each of the six periods can be selected, and the chart shows that period's backend history.
- **SC-003**: A person can pan to older history and keep the same candle in view after older candles are inserted.
- **SC-004**: While the stock is trading, the latest candle updates without a page refresh, and a completed minute replaces any provisional minute.
- **SC-005**: After a live interruption, the previously loaded history is still visible, and missed candles appear after recovery.
- **SC-006**: Every listed chart state keeps the frame's dimensions and exposes a matching status or retry.
- **SC-007**: A rapid symbol or period change never leaves the previous selection's candles on screen.
- **SC-008**: Feature 013 header, watchlist, stats, back navigation and unknown-symbol behaviour still work with the chart present.

### Required scenarios

Each scenario is independently testable.

1. **Every supported historical period**: **Given** a detail page, **When** 1D, 1W, 1M, 3M, 1Y or 5Y is selected, **Then** that period's backend history is requested and shown, using the resolution and window the backend returns.
2. **Rapid symbol or period change**: **Given** history for one selection is still in flight, **When** the person switches to another symbol or period and a late response for the previous selection arrives, **Then** the chart shows only the current selection.
3. **Incoming quote before history completes**: **Given** history is still loading, **When** a live quote arrives, **Then** the quote is buffered and later applied to the provisional open minute without inventing historical candles.
4. **Completed minute replacing a provisional minute**: **Given** a provisional minute built from live prices, **When** the authoritative minute candle arrives, **Then** that minute's values are replaced completely, including volume, trade count and VWAP.
5. **Earlier candle correction that reduces a previous high**: **Given** a displayed candle, **When** a correction for that candle's original timestamp arrives with a lower high, **Then** the chart shows the corrected high and does not keep the previous high.
6. **Multiple distinct candles arriving together**: **Given** several distinct candles in one live delivery, **When** they are applied, **Then** every distinct candle is kept.
7. **Overlapping historical page**: **Given** an older page that overlaps already loaded candles, **When** it is applied, **Then** each time appears once.
8. **Server-shifted window**: **Given** the backend moved a window because of a weekend, holiday or closed session, **When** older history is requested, **Then** the next request continues from the returned window.
9. **Repeated left-edge callbacks**: **Given** fewer than ten candles remain before the left edge, **When** that condition is reported repeatedly while one older request is in flight, **Then** only one older request runs.
10. **Empty terminal history page**: **Given** an older page with no candles and `hasMore=false`, **When** it is applied, **Then** older loading stops and the already loaded chart remains.
11. **Network interruption across candle boundaries**: **Given** a live chart, **When** connectivity drops across one or more candle boundaries and later returns, **Then** history remains, missed candles are restored, and stale data is not shown as live.
12. **Detail screen blur and refocus**: **Given** a focused detail chart, **When** the page loses focus and later regains it, **Then** chart subscriptions are released on blur, restored on focus, and other consumers keep the subscriptions they still need.
13. **Partial channel refusal**: **Given** a focused detail page, **When** bars are refused, **Then** prices and history remain usable. **When** quotes are refused, **Then** prices and bars remain usable. The refused optional channel is retried on the next focus.
14. **Chart cleanup and remounting**: **Given** a mounted chart, **When** the page unmounts and later remounts, **Then** no previous chart instance, listener or pending update remains, and the new chart shows the current selection.

## Assumptions

- The person is already signed in as the existing guest session. Authentication is unchanged.
- History continues to come from `GET /v1/instruments/{symbol}/bars` as specified in feature 005. Period requests send only the period. Older requests send the resolution and the oldest returned `from` as exclusive `before`. Explicit one-minute windows are used only as the feature 006 client rules require, to complete the current candle.
- Live data continues to use the single authenticated `/v1/stream` connection. Feature 006 client rules in [`../specs/006-live-bars/quickstart.md`](../../../specs/006-live-bars/quickstart.md) §2 are authoritative for provisional prices, authoritative minutes, aggregation, daily and weekly candles, corrections and reconnect repair.
- Feature 010 already loads period history and older pages. This feature adds the chart, period control, older-history trigger, live merge and recovery on the detail page.
- Cached history may be reused under the existing history freshness rules.
- Crypto and other history-only instruments have history and no live prices or candles. Their charts still load from history.
- The backend remains the authority for stock versus crypto, sessions, holidays, period boundaries and resolutions. The frontend may derive an older pagination window from a returned window, as feature 010 already does.
- TradingView Lightweight Charts is the chart library named by the architecture. Its attribution, notice and link are a product requirement of that library.
- Horizontal chart gestures and vertical page scrolling must both remain usable on a phone-sized screen.
- Web remains subject to the existing backend origin rules in `docs/data-layer.md`.
- Implementation design, including how the chart is hosted on each platform, belongs in the plan.

## Out of Scope

- Buy and sell functionality
- Technical indicators
- A separate volume chart
- Other chart types
- Changes to instrument ranking
- Changes to watchlist behaviour
- New backend endpoints
- Direct access to market-data providers
- Redesigning the stock detail screen
