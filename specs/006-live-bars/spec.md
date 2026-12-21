# Feature Specification: Live Candles and Upstream Capacity

**Feature Branch**: `006-live-bars`

**Created**: 2026-12-19

**Status**: Draft

**Input**: User description: "Feature 006: authoritative live candles for the chart, and a correct upstream capacity rule. Live candles. Today the price stream (feature 001) sends sampled prices, which can't reproduce a candle's true high, low, volume, trade count or VWAP. A client can now also subscribe to candle data for a symbol, built by the market data provider from every trade: minute candles, sent right after each minute ends, including pre-market and after-hours; corrections to a recent minute candle when late trades arrive; the running daily candle, updated every minute while the market is open. Subscribing to prices stays as it is; candles are a separate, opt-in choice per symbol, so screens that only show prices don't receive candle data. The app subscribes to candles for at most one symbol at a time (the stock detail screen). Candle data is subscribed at the provider only while a client wants it. Candle times are Unix seconds (the start of the minute or the day), matching the chart history endpoint. A correction carries the same time as the candle it replaces. Distinct candles are never dropped for slow clients; only older versions of the same candle are. The chart history endpoint (feature 005) also accepts a one-minute resolution for explicit windows, so the app can load the minutes of the current candle before live minute candles take over. Capacity. The provider allows 30 subscriptions per account, counted per symbol per channel. Prices use two channels per symbol and candles three. The backend counts subscriptions, not symbols, across all clients, and refuses any request that would exceed 30 with a clear error for the symbols that don't fit, so the provider never rejects a subscription. Typical use fits: the detail screen needs 5, and a list's visible rows need 2 each. Out of scope: combining minutes into 5-minute or longer candles (the app does this), weekly candles from the provider, crypto."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - The chart's latest candle grows with real minute candles (Priority: P1)

A user opens a stock's detail screen. The app loads the chart's history, then subscribes to that stock's candles on the live connection. Right after each minute ends, the app receives that minute's complete candle: open, high, low, close, volume, trade count and volume-weighted average price. The chart's current candle shows the true high, low and volume instead of values guessed from sampled prices. This works in pre-market and after-hours too. When the user leaves the screen, the app unsubscribes.

**Why this priority**: This is the reason for the feature. Without it, the chart's newest candle is wrong whenever the price moves between samples.

**Independent Test**: Subscribe one connection to a stock's candles while it trades. Within seconds of each minute ending, a candle for that minute arrives, and its values equal the one-minute history bar for the same minute fetched afterwards.

**Acceptance Scenarios**:

1. **Given** a signed-in connection subscribed to AAPL candles during market hours, **When** a minute in which AAPL traded ends, **Then** the connection receives one minute candle for AAPL whose time is the start of that minute in Unix seconds.
2. **Given** the same subscription at 07:30 New York time (pre-market), **When** a minute with trades ends, **Then** a minute candle arrives the same way.
3. **Given** a minute in which AAPL did not trade, **When** it ends, **Then** no candle is sent for it; nothing is invented.
4. **Given** a connection subscribed to AAPL prices only, **When** minutes end, **Then** it receives no candle messages.
5. **Given** the last connection subscribed to AAPL candles unsubscribes or disconnects, **When** that happens, **Then** the system stops receiving AAPL candle data from the provider and frees those subscriptions.

---

### User Story 2 - Subscriptions never exceed the provider's limit (Priority: P1)

Many users share one provider account, which allows 30 subscriptions, counted per symbol per channel. The system counts the subscriptions in use across all clients: 1 per symbol with prices (trades), 1 per symbol with live bid and ask (quotes) and 3 per symbol with candles. Quotes and candles that don't fit are refused with a clear error naming the symbols and the channel, so the provider never has to reject a request. Prices are never refused: a symbol past the limit gets its price from the snapshots API on every backfill run and moves to the live stream, first come first served, when room frees *(owner decision 2026-12-20)*. Typical use fits easily: the detail screen needs 5, and each visible row of a list needs 1.

**Why this priority**: If the provider rejects a subscription, the live data for everyone on the account becomes unreliable. Counting correctly is as important as the candles themselves.

**Independent Test**: With a fake provider that enforces the 30-subscription limit, subscribe price, quote and candle symbols from several connections until the total reaches 30. The next quotes or candles request is refused for the symbols that don't fit, the next prices request is polled instead, the provider never answers with a limit error, and freeing subscriptions moves polled symbols to the stream.

**Acceptance Scenarios**:

1. **Given** 24 symbols subscribed to prices (24 subscriptions) and nothing else, **When** a client subscribes to TSLA candles (3 more), **Then** it is accepted: 27 in use.
2. **Given** 28 in use (28 symbols with prices), **When** a client subscribes to NVDA candles (3 more would make 31), **Then** it is refused with a limit error naming NVDA as a candle subscription, and nothing changes upstream.
3. **Given** 29 in use, **When** a client subscribes to prices for AMD and INTC in one request, **Then** AMD is streamed (30 in use) and INTC is accepted too, priced from the snapshots API until room frees; no error is sent.
4. **Given** 27 in use, **When** a client subscribes to NVDA candles, **Then** it is accepted: exactly 30 is within the limit.
5. **Given** a symbol another client already receives prices for, **When** a second client subscribes to its prices, **Then** no subscription is added and the count doesn't change.
6. **Given** 30 symbols subscribed to prices and no candles (30 in use), **When** the detail screen asks for candles or quotes of one of them, **Then** that subscription is refused with a limit error naming the channel, and its prices keep flowing.
7. **Given** 30 in use and INTC polled, **When** the last client of a streamed symbol unsubscribes, **Then** INTC moves to the live stream (30 in use) and stops being polled.

---

### User Story 3 - Late trades correct a recent candle (Priority: P2)

Sometimes trades for a minute are reported after that minute's candle was sent. The provider then sends a corrected version of the candle. The app receives it with the same time as the original and replaces the candle on the chart.

**Why this priority**: Without corrections, the chart keeps a candle that no longer matches the history the user sees after a reload. This matters less than receiving candles at all.

**Independent Test**: With a fake provider, send a minute candle and then a correction for the same minute. The subscribed connection receives both, in that order, with the same time, and the second is marked as a correction and carries the corrected values.

**Acceptance Scenarios**:

1. **Given** a connection subscribed to AAPL candles that received the 14:31 candle, **When** the provider corrects the 14:31 candle, **Then** the connection receives a minute candle with the 14:31 start time, marked as a correction and carrying the corrected values.
2. **Given** a slow connection that hasn't yet been sent the original 14:31 candle, **When** the correction arrives, **Then** the connection receives only the corrected version of 14:31, never the original after it.

---

### User Story 4 - Load the current candle's minutes before going live (Priority: P2)

When the user opens a chart whose current candle is longer than a minute, such as a 5-minute candle on the 1D view, the app needs the minutes of that candle that have already passed. It asks the chart history endpoint for one-minute bars over an explicit window, from the current candle's start to now. It combines them with the live minute candles that follow, so the current candle is correct from the moment the screen opens.

**Why this priority**: Without it, the current candle is wrong until it ends. It is a small change to an existing endpoint.

**Independent Test**: Ask the history endpoint for an explicit window at one-minute resolution covering the last few minutes. The response holds one bar per traded minute and reports a one-minute resolution and the window used.

**Acceptance Scenarios**:

1. **Given** a signed-in user, **When** the app asks for AAPL bars at one-minute resolution from 14:30 to 14:33, **Then** it receives the bars starting at 14:30, 14:31 and 14:32 that had trades, oldest first, and the response reports a one-minute resolution.
2. **Given** a request for a period such as 1D, **When** it is served, **Then** its resolution is unchanged: periods never use one-minute bars, and a period can't be combined with a resolution.
3. **Given** a one-minute window that would hold more than 2,000 bars, **When** it is requested, **Then** it is refused as too large, like any other resolution.

---

### User Story 5 - The day's candle stays current (Priority: P3)

On a daily chart, the last candle is today's. While the market is open, the app receives the running daily candle about once a minute: the day's open, high and low, the latest close, and the volume, trade count and volume-weighted average price so far. The daily chart's last candle stays accurate without reloading history.

**Why this priority**: It serves the longer periods (3M, 1Y), which change slowly. Minute candles already cover the intraday views.

**Independent Test**: With a fake provider sending daily updates, a subscribed connection receives each one, with the start of the trading day as its time.

**Acceptance Scenarios**:

1. **Given** a connection subscribed to AAPL candles during market hours, **When** the provider updates the daily candle, **Then** the connection receives a daily candle for AAPL whose time is the start of today's trading day, the same time the history endpoint gives today's daily bar.
2. **Given** the market is closed, **When** time passes, **Then** no daily candles are sent.

---

### Edge Cases

- **Candles without prices, or both**: the two subscriptions are independent. Unsubscribing from prices leaves candles flowing, and the other way round. A symbol subscribed to both uses 5 subscriptions.
- **Subscribing to something already held**: harmless; the client still receives each message once, and no subscription is added.
- **A request that partly fits**: the symbols that fit are accepted and the rest are refused in the same answer. Symbols are taken in the order the client listed them.
- **Capacity freed**: when the last client unsubscribes from a symbol's channel, or disconnects, its subscriptions are released at once and can be used by the next request.
- **Several clients want the same symbol's candles**: the provider is asked once.
- **A correction for a minute the client no longer shows**: still delivered; the app decides what to do with it.
- **A client that stops reading entirely**: it is closed as a slow client under feature 001's rule. Distinct candles are never dropped while it is connected.
- **Unknown or crypto symbol**: no candles ever arrive for it. The client is told the symbol is unavailable, as for prices.
- **The provider connection drops**: clients are told the stream is reconnecting, as for prices. After it reconnects, every symbol and channel still wanted is subscribed again, within the same limit. Minutes that ended during the outage are not replayed; the app reloads them from history.
- **Day boundaries**: the first daily candle of a new trading day carries the new day's start time.
- **Invalid requests** (bad symbol format, too many symbols in one message, an unknown channel, unknown message type): refused with feature 001's errors; the connection stays open.
- **The provider rejects a subscription anyway** (for example, its limit changed): the affected symbols are refused to the clients that asked, with the same limit error, and the count is corrected.

## Requirements *(mandatory)*

### Functional Requirements

**Subscribing to candles**

- **FR-001**: A signed-in client on the live connection (feature 001) MUST be able to subscribe and unsubscribe to candles for one or more symbols, separately from prices. A request that names no channel MUST behave exactly as today (prices).
- **FR-002**: Candle subscriptions MUST follow feature 001's symbol rules:
  - format check only (1 to 15 letters, digits, `.` or `-`), case-insensitive;
  - at most 30 symbols per message;
  - invalid symbols are reported individually, and the valid ones are still processed.
- **FR-003**: A client MUST receive candles only for symbols it subscribed to candles for, and prices only for symbols it subscribed to prices for.
- **FR-004**: The system MUST hold a symbol's candle subscription at the provider only while at least one client is subscribed to that symbol's candles. Ten clients subscribed to the same symbol's candles MUST use one provider subscription.
- **FR-005**: A client disconnecting MUST count as unsubscribing from all its price and candle subscriptions.

**Capacity**

*(Amended 2026-12-20, owner decision: prices are trades only; quotes are their own channel; prices past the limit are polled, never refused.)*

- **FR-010**: The system MUST count provider subscriptions, not symbols: 1 for each symbol streamed with prices (trades), 1 for each symbol with quotes (live bid and ask) and 3 for each symbol with candles, across all clients. A symbol with all three counts 5.
- **FR-011**: The total MUST never exceed 30. Before asking the provider, the system MUST admit the requested symbols in the order listed: what fits is subscribed; quotes and candles that don't fit are refused; prices that don't fit are polled (FR-016).
- **FR-012**: Refused quotes and candles MUST get a clear limit error that names the symbols and the channel (quotes or bars). Accepted symbols in the same request MUST be processed normally.
- **FR-013**: A request for something a client or another client already holds MUST NOT add to the count.
- **FR-014**: Subscriptions MUST be released when the last client holding a symbol's channel unsubscribes or disconnects, and MUST be counted as free immediately. Freed room MUST go to polled price symbols first, first come first served. Unsubscribing a symbol's prices also releases the client's quotes on it.
- **FR-015**: If the provider rejects a quotes or candles subscription despite these checks, the system MUST refuse those symbols to the clients that asked, with the same limit error, and correct its count. If it rejects prices, the symbols MUST be polled instead, without an error.
- **FR-016**: A price symbol past the limit MUST still be accepted and tracked, and priced from the snapshots API on every backfill run (every 2 seconds); a run publishes it only when its trade is newer. With prices only, 30 symbols stream live.

**Candles**

- **FR-020**: Each candle MUST carry the symbol, its kind (minute or daily), its start time in Unix seconds, open, high, low and close prices, volume, trade count, volume-weighted average price, and whether it is a correction. Each field MUST have the same unit and meaning as in the chart history endpoint's bars (feature 005).
- **FR-021**: A minute candle's time MUST be the start of its minute. A daily candle's time MUST be the start of its trading day, exactly as the history endpoint reports daily bars.
- **FR-022**: Minute candles MUST be sent for every minute with trades, including pre-market and after-hours, as soon as the provider delivers them.
- **FR-023**: A correction MUST carry the same symbol, kind and time as the candle it replaces, and MUST be marked as a correction.
- **FR-024**: The running daily candle MUST be sent each time the provider updates it while the market is open (about once a minute).
- **FR-025**: The system MUST NOT create, combine, fill or alter candle values; it forwards the provider's values. Combining minutes into longer candles is the app's job.
- **FR-026**: Candles MUST use the same data feed and split adjustment as the history endpoint, so a live candle equals the history bar for the same symbol, kind and time once no more corrections arrive.

**Delivery**

- **FR-030**: Distinct candles (a different symbol, kind or time) MUST NOT be dropped for slow clients. Only an older version of the same candle that hasn't been sent yet MAY be replaced by a newer one.
- **FR-031**: For one client, candles of the same symbol and kind MUST be delivered in the order received, and an older version of a candle MUST never be delivered after a newer version.
- **FR-032**: Candle delivery MUST NOT delay price delivery to the same client or delivery to other clients, and reading from the provider MUST NOT wait on any client.
- **FR-033**: A client that can't accept messages MUST be closed under feature 001's slow-client rule, so no client's waiting candles grow without limit.
- **FR-034**: When the provider connection is reconnecting or unavailable, candle subscribers MUST be told through the same status message as price subscribers. Candles for minutes that ended during an outage are not replayed.
- **FR-035**: A symbol that will never have candles (unknown or crypto) MUST be reported as unavailable to its candle subscribers, within the same time as for prices, whether or not it is also subscribed to prices.
- **FR-036**: Candle data MUST NOT expose provider names, provider field names, provider error text or credentials. Individual candles MUST NOT create log lines; periodic totals are reported instead.

**History at one-minute resolution**

- **FR-040**: The chart history endpoint (feature 005) MUST also accept a one-minute resolution, for explicit windows only. Periods keep their resolutions.
- **FR-041**: One-minute windows MUST follow every existing rule for explicit windows: the window runs from `from` (inclusive) to `to` (exclusive); a window entirely in a closed period is moved back; a window is cut at the present moment; a window holding more than 2,000 bars is refused; kept results are reused only for the same symbol, resolution and window, and for no longer than one minute while the window reaches the present.

### Key Entities

- **Channel**: what a client subscribes to for a symbol: *prices* (feature 001) or *candles*. Each has a provider cost: 2 for prices, 3 for candles.
- **Candle**: a symbol's trading summary over one minute or one trading day: kind, start time (Unix seconds), open, high, low, close, volume, trade count, volume-weighted average price, and a correction flag.
- **Provider subscription count**: the total cost of every symbol and channel held at the provider, shared by all clients, never above 30.
- **Waiting candle**: a candle not yet sent to one client, identified by symbol, kind and time. A newer version replaces it; a different candle never does.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: During market hours, a subscribed client receives each traded minute's candle within 5 seconds of the provider delivering it, for 99% of minutes.
- **SC-002**: Over a full trading session, every live minute candle received, after its last correction, equals the one-minute history bar for the same symbol and minute.
- **SC-003**: Under any mix of clients subscribing and unsubscribing prices and candles, the provider is never asked for more than 30 subscriptions and never answers with a limit error; checked with a fake provider over at least 1,000 random requests.
- **SC-004**: A detail screen (one symbol with prices and candles) plus 12 visible list rows with prices fit within the limit at the same time.
- **SC-005**: A client that falls behind for 30 seconds and then recovers receives every distinct candle from that period for its subscribed symbols, each exactly once and in its latest version.
- **SC-006**: A client subscribed only to prices receives zero candle messages, and its price delivery is unchanged: at most one batch every 100 ms.
- **SC-007**: Within 2 seconds of opening the 1D chart, the app can show a correct current 5-minute candle by combining one-minute history with live minute candles.

## Assumptions

- **Same live connection and sign-in as prices.** Candles use feature 001's connection, authentication, token refresh, status messages and error messages. No new connection or endpoint is added for live data.
- **The app subscribes to candles for one symbol at a time**, on the detail screen, and only to prices for rows on screen. The server doesn't enforce a per-client candle limit; the shared count protects the account.
- **Provider counting** (30 per account, one per symbol per channel, three channels for candles) is as stated in the request; feature 001 confirmed it for prices. The plan confirms it for candle channels.
- **Same data feed as history.** The provider builds candles from every trade on the same free data feed the history endpoint uses, so live candles and history agree. On that feed some minutes have no trades and therefore no candle.
- **Corrections cover recent minutes only**, as the provider defines them. The system forwards whatever corrections it receives.
- **"While the market is open"** for daily candles means whenever the provider sends daily updates; the system does not decide market hours for candles.
- **No snapshot when subscribing to candles.** The app loads what already happened from the history endpoint (User Story 4), and live candles take over from there.
- **Joining history and live candles is the app's job**: buffer live candles, load history, then keep the live candles newer than the last history bar (architecture §7.4).
- **Feature 001's limit becomes this rule.** Its "15 symbols" cap becomes 30 streamed symbols, and past that symbols are polled instead of refused (FR-016). Lists lose live bid and ask: only a client that subscribes to `quotes` gets them.
- **Depends on** feature 001 (live connection, subscription counting, slow-client rule, status messages) and feature 005 (history endpoint, window rules, caching).
- **Out of scope:** combining minutes into 5-minute or longer candles, weekly candles from the provider, and crypto.
