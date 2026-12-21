# Feature Specification: Price history

**Feature Branch**: `005-price-history`

**Created**: 2026-12-19

**Status**: Draft

**Input**: User description: "Feature 005: price history for one instrument, for the chart on the stock detail screen. GET /v1/instruments/{symbol}/bars returns an instrument's bars (time, open, high, low, close, volume, trade count, volume-weighted average price), oldest first, for US stocks (AAPL, BRK.B) and crypto (BTCUSD). The server asks the market data provider which kind of instrument a symbol is; the app never has to say. Every request requires the signed-in user's access token (feature 003). The app asks in one of two ways, never both: a period (1D, 1W, 1M, 3M, 1Y, 5Y), or an explicit window: a bar size (resolution) plus from and to as Unix timestamps in seconds, from inclusive, to exclusive. The server uses US market hours internally to choose windows … Every response says which resolution and window it actually used, and whether older data exists. Prices are adjusted for stock splits. Intervals with no trades have no bar. No data → 200 with an empty list. A window that would hold more than 2,000 bars is refused; results are kept on the server for up to an hour. If the provider fails or is rate limiting, a cached copy is served when available; otherwise a 'try again' error. Out of scope: live updates, market open/closed status, indicators, the app's chart code."

## Clarifications

### Session 2026-12-19

- Q: How are kept results matched to later requests? → A: By symbol and resolution (and window): a request at a different resolution never reuses another resolution's result; it asks the provider and is kept separately, and so on for each resolution.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See a chart for a period (Priority: P1)

On an instrument's detail screen, the user taps a period button (1D, 1W, 1M, 3M, 1Y or 5Y) and sees that instrument's price history for the period. The server picks a sensible bar size and time window; the app only names the period. The same works for a stock and for a cryptocurrency, without the app saying which it is.

**Why this priority**: This is the chart itself. Without it the detail screen has no history at all.

**Independent Test**: With a signed-in token, ask for AAPL with each period and for BTCUSD with each period. Each response holds bars oldest first, all inside the reported window, at the reported bar size, and the window matches the period rules below.

**Acceptance Scenarios**:

1. **Given** a weekday at 10:00 a.m. New York time, **When** the user asks for AAPL 1D, **Then** the window is today's trading session from its pre-market start, and the bars run from the pre-market start up to now.
2. **Given** a Saturday, **When** the user asks for AAPL 1D, **Then** the window is Friday's full trading session, pre-market to after-hours (or the last trading day before it, if Friday was a holiday).
3. **Given** a time before the pre-market has started (for example 2:00 a.m. on a Tuesday), **When** the user asks for AAPL 1D, **Then** the window is the previous trading day's session.
4. **Given** any time, **When** the user asks for AAPL 1W, **Then** the window covers the five most recent trading sessions, and no bars fall on nights, weekends or holidays.
5. **Given** any time, **When** the user asks for BTCUSD 1D, **Then** the window is the last 24 hours ending now; for 1W, the last 7 days.
6. **Given** a stock that split during the period, **When** the user asks for 1Y, **Then** prices before the split are adjusted so the chart shows no false drop.
7. **Given** a request with no valid access token, **When** it asks for any bars, **Then** it is refused as unauthenticated.

---

### User Story 2 - Scroll back for older data (Priority: P2)

While viewing a chart, the user scrolls to the left edge. The app sends the returned resolution and oldest returned from as an exclusive before cursor. The server returns up to 200 actual candles across gaps in chronological order. A final empty cursor page reports from=0 and to=before. Each response tells the app the exact window it used and whether anything older exists, so the app knows where to ask next and when to stop.

**Why this priority**: It extends the chart beyond one period. The chart is usable without it, but scrolling back is an expected interaction.

**Independent Test**: Take a period response, then ask for the same resolution with before equal to its start. The new bars all fall before the first window, and repeating the step walks back in time until the response says no older data exists.

**Acceptance Scenarios**:

1. **Given** a 1M response for AAPL with window start S at hourly bars, **When** the app asks for hourly bars from S minus 30 days to S, **Then** it gets the bars in that window, oldest first, and the response reports that window and bar size.
2. **Given** an explicit stock window that falls entirely on a weekend, **When** the app asks for it, **Then** the window is moved back so it ends at the end of the previous trading session, keeping its length, and the response reports the moved window.
3. **Given** an explicit crypto window on a weekend, **When** the app asks for it, **Then** the window is used as given, never moved.
4. **Given** a window that reaches back before the instrument's earliest available data, **When** the app asks for it, **Then** it gets whatever bars exist and the response says no older data exists.
5. **Given** a window that would hold more than 2,000 bars at the requested bar size, **When** the app asks for it, **Then** it is refused with an error saying the window is too large.

---

### User Story 3 - Charts stay available when the data source struggles (Priority: P3)

When the market data provider is failing or limiting requests, a user who opens a chart that was recently loaded still sees it. If nothing is stored, the user gets a clear "try again" message instead of a broken chart.

**Why this priority**: It protects the experience during outages, but only matters once the chart works.

**Independent Test**: Load a chart, make the provider fail, and load it again: the same bars come back. Ask for a chart that was never loaded while the provider fails: the response is a "try again" error.

**Acceptance Scenarios**:

1. **Given** AAPL 1M was loaded 10 minutes ago, **When** the provider is failing and the user asks for AAPL 1M again, **Then** the earlier result is returned.
2. **Given** BTCUSD 1Y was never loaded, **When** the provider is failing and the user asks for it, **Then** the user gets an error asking them to try again, not an empty chart.
3. **Given** the same chart requested twice within a few seconds, **When** the provider is healthy, **Then** the second request does not reach the provider.
4. **Given** AAPL was just loaded at 5-minute bars, **When** the user asks for AAPL at 30-minute bars, **Then** the request reaches the provider, and its result is kept separately from the 5-minute one.

---

### Edge Cases

- **Unknown symbol** (well formed, but the provider doesn't know it): 200 with an empty list, as for any window with no trades.
- **Badly formed symbol** (spaces, slashes, more than 15 characters): refused with an invalid-symbol error, using the same rule as the watchlist (feature 004).
- **Both a period and a window, or neither**: refused with an error saying to send one or the other.
- **A window with only some of its parts** (for example `from` without `to`, or no resolution): refused as an invalid window.
- **`from` not before `to`**, or either not a whole number of seconds: refused as an invalid window.
- **`to` in the future**: the window end is cut to the present moment, and the response reports the shortened window.
- **An early-close day** (for example the day after Thanksgiving): the 1D window ends when that day's session ends, per the exchange calendar.
- **A window partly inside a closed period** (for example Friday afternoon into Saturday): used as given; only windows lying entirely in a closed period are moved.
- **Quiet intervals**: a 5-minute interval or a day with no trades has no bar. Gaps are left as gaps.
- **Today's session has started but no trade yet**: 200 with an empty list for that window.
- **Same symbol, different resolution** (for example AAPL 1D at 5 minutes, then AAPL 1W at 30 minutes): the second request asks the provider and is kept on its own; bars are never combined or converted between resolutions.
- **The provider is rate limiting**: treated like a provider failure (cached copy if there is one, otherwise "try again").

## Requirements *(mandatory)*

### Functional Requirements

**Asking for bars**

- **FR-001**: The system MUST return the price history of one instrument, identified by its symbol in the request path, as a list of bars ordered oldest first.
- **FR-002**: Each bar MUST carry its start time (Unix seconds), open, high, low and close prices, volume, trade count and volume-weighted average price.
- **FR-003**: The system MUST accept exactly one mode. Send a period (1D, 1W, 1M, 3M, 1Y, 5Y), an explicit window (resolution, from, to), or a backward cursor (resolution, before). Reject mixed or missing modes.
- **FR-004**: Cursor resolutions MUST match the chart choices of 5 minutes, 30 minutes, 1 hour, 1 day and 1 week. Fixed windows also accept 1 minute for feature 006.
- **FR-005**: An explicit window MUST cover times from `from` (inclusive) to `to` (exclusive), both Unix seconds.
- **FR-006**: The system MUST determine whether a symbol is a US stock or a cryptocurrency itself; the request never says which.
- **FR-007**: Symbols MUST be checked for format only, with the watchlist rule (1 to 15 letters, digits, `.` or `-`), and treated case-insensitively. Crypto pairs are written without a separator (for example `BTCUSD`).

**Choosing the window**

- **FR-010**: Each period MUST map to a fixed resolution: 1D → 5 minutes, 1W → 30 minutes, 1M → 1 hour, 3M and 1Y → 1 day, 5Y → 1 week.
- **FR-011**: For a stock, 1D MUST be the most recent trading session including pre-market and after-hours: today's session if it has started, otherwise the previous trading day's. The session's start and end MUST come from the exchange calendar, so weekends, holidays and early closes are respected.
- **FR-012**: For a stock, 1W MUST cover the five most recent trading sessions, from the start of the oldest to the end of the newest (or the present moment, if that session is in progress).
- **FR-013**: For a stock, 1M, 3M, 1Y and 5Y MUST end at the present moment and start 1, 3, 12 or 60 calendar months earlier.
- **FR-014**: For a cryptocurrency, 1D MUST be the last 24 hours and 1W the last 7 days, both ending now; 1M, 3M, 1Y and 5Y follow FR-013. Crypto windows are never moved.
- **FR-015**: An explicit stock window lying entirely outside trading sessions (a night, weekend or holiday) MUST be moved back so it ends at the end of the most recent session before it, keeping its length. A window that overlaps any session MUST be used as given.
- **FR-016**: A window whose end is in the future MUST be cut to end at the present moment.
- **FR-017**: A window that would hold more than 2,000 bars at its resolution (window length divided by bar size) MUST be refused with a window-too-large error. Every period MUST fit within this limit.

**What the response says**

- **FR-020**: Every successful response MUST report the resolution and the window (start and end, Unix seconds) actually used, after any moving or cutting.
- **FR-021**: Period and cursor pages MUST report whether a bar exists strictly before the returned start. Fixed windows retain their nonempty flag. Cursor pages use resolution (excluding 1Min) and positive Unix-second before alone, with the same clock skew as to. The 2,000 grid interval cap applies to windows only.
- **FR-022**: Stock prices MUST be adjusted for stock splits.
- **FR-023**: Intervals with no trades MUST have no bar. The system MUST NOT fill gaps or invent values.
- **FR-024**: When there is no data (unknown symbol, or no trades in the window), the response MUST be a success with an empty list, still reporting the resolution and window.

**Errors, limits and access**

- **FR-030**: Every request MUST carry a valid access token from feature 003. Without one, it MUST be refused as unauthenticated.
- **FR-031**: Invalid symbols, periods, resolutions and windows MUST each be refused with a distinct error code and a message that says what is accepted.
- **FR-032**: Results MUST be kept on the server per symbol, resolution and window, and reused only by a request for the same symbol, resolution and window. A request at a different resolution MUST NOT reuse or derive from another resolution's result; it asks the provider and its result is kept separately. A window ending at the present moment counts as the same window until the current bar at its resolution ends. A result whose window lies entirely in the past MAY be reused for up to one hour. A result whose window reaches the present moment MUST be reused for no longer than one bar at its resolution, and never longer than one hour.
- **FR-033**: If the provider fails or is rate limiting, the system MUST return a kept result for the same request if one exists, even if it is past its normal reuse time, and otherwise a "try again" error.
- **FR-034**: Responses MUST NOT expose provider names, provider field names, provider error text or credentials.
- **FR-035**: Responses MUST NOT be stored by clients or intermediaries; every response, including errors, is marked as not to be cached.

### Key Entities

- **Bar**: one interval of trading for one instrument. Start time, open, high, low, close, volume, trade count, volume-weighted average price.
- **Resolution**: the length of each bar: 5 minutes, 30 minutes, 1 hour, 1 day or 1 week. Kept results are separate for each resolution.
- **Period**: a named view (1D, 1W, 1M, 3M, 1Y, 5Y) that fixes a resolution and a window rule.
- **Window**: a time range with an inclusive start and exclusive end, in Unix seconds.
- **Trading session**: one day's US stock trading, from pre-market start to after-hours end, as the exchange calendar gives it.
- **Instrument kind**: US stock or cryptocurrency, decided by the server from the symbol.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A user tapping any period sees the chart's data within 2 seconds in 95% of requests, and within 0.5 seconds when the same chart was loaded in the last minute.
- **SC-002**: For every period and both instrument kinds, every returned bar lies inside the reported window, at the reported resolution, oldest first, with no duplicates.
- **SC-003**: Across a full calendar year of dates (weekends, all exchange holidays and early-close days included), a stock 1D request never returns a window that falls on a closed day, and a 1W request always covers exactly five sessions.
- **SC-004**: No single request reads more than 2,000 bars from the market data provider, and a request repeated within its reuse time reads none.
- **SC-005**: A user scrolling back repeatedly from any period reaches the instrument's oldest available data without gaps or overlaps between consecutive windows, apart from closed periods, which hold no bars.
- **SC-006**: During a provider outage, 100% of chart requests that were successfully served in the last hour still return data.
- **SC-007**: Every invalid request gets an error whose code names the problem (symbol, period, resolution, window, window too large), checked for each code.

## Assumptions

- **Crypto symbols are written `BTCUSD`**, as the description gives them. The architecture document (§6, Proposed) suggested `BTC-USD`; the plan must update the architecture to match this feature.
- **Only USD crypto pairs and US stocks** are supported; other markets are out of scope.
- **Trading sessions run 4:00 a.m. to 8:00 p.m. New York time** on normal days, with the end moved earlier on early-close days, as the exchange calendar gives them.
- **Scrolling back reuses the resolution** of the response the app already has. Resolutions are limited to the five the periods use (FR-004); finer or other bar sizes are out of scope.
- **The window-size check is arithmetic** (window length divided by bar size), so it may refuse a window that would hold fewer real bars because of nights and weekends. With the limits above, every period passes.
- **"Older data exists"** looks only at whether a bar exists before the window start, not how much.
- **A cached copy served during an outage carries no extra marker.** The response reports its window, which already shows how current it is.
- **Stock data is the free, delayed feed** decided in the architecture. Recent minutes may be missing from intraday stock charts; live prices (feature 001) fill the latest point.
- **Dependencies**: feature 003 for the access token and the verified user. No user data is read or stored by this feature.
- **Out of scope**: live updates to the chart (feature 001), market open/closed status (a separate endpoint), indicators, and the app's chart code.
