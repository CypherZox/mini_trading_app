# Feature Specification: Live Quotes for the Most Active US Stocks

**Feature Branch**: `001-most-active-quotes`

**Created**: 2026-12-17

**Status**: Draft

**Input**: User description: "Backend feature: live quotes for the most active US stocks. The backend exposes the 24 most active US stocks (ranked by volume) to clients, each with: the live price while the market is open, or the last known price when it is closed; the change since the previous close, in dollars and in percent; volume, trade count and rank. Clients get the list over REST and receive live price updates over the existing client WebSocket (/v1/stream) after subscribing. Every price records where it came from (live stream or REST fallback) for tracing. If a symbol has no price from the live stream, the backend fills it from Alpaca's REST API and pushes it to subscribed clients the same way as a live update. Provider keys never leave the backend."

## Clarifications

### Session 2026-12-18

- Q: Should ETFs and leveraged funds count as "stocks", or only company shares? → A: Everything in the volume ranking counts, including ETFs and leveraged funds.
- Q: May stocks enter and leave the list during the day, or is it fixed once per day? → A: The ranking is fixed once per day.
- Q: Does this list replace the fixed instrument list, and what happens to a watchlisted stock outside the top 24? → A: One list of 24 per user: their watchlist first, then the most active stocks not already in it. The watchlist is capped at 24.
- Q: When each day should the ranking be chosen, and which day's volume should it use? → A: After each trading day closes, using that day's final volume. It is shown until the next trading day closes.
- Q: When users' lists together contain more than 30 different stocks, how should the extra stocks get prices? → A: This can't happen, because the app has one user. Their list holds at most 24 stocks, so every stock in it streams live.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See my stocks and today's most active stocks (Priority: P1)

A signed-in guest opens the app and sees one list of 24 stocks: the ones they starred first, then the most active US stocks in rank order. Each shows its price, change since the previous close, volume and trade count. This works at any hour, including nights, weekends and holidays.

**Why this priority**: It is the app's main screen, and it is useful even without live updates.

**Independent Test**: With 0, 5 and 24 watchlisted stocks, request the list during and outside market hours. Check that it always holds 24 entries in the right order, with every field filled in and the correct market status.

**Acceptance Scenarios**:

1. **Given** the market is open and the user has no watchlisted stocks, **When** they request the list, **Then** they receive the 24 most active stocks ranked 1 to 24 by volume, each with price, dollar change, percent change, volume, trade count and price time.
2. **Given** a user with 5 watchlisted stocks, one of them ranked 3rd, **When** they request the list, **Then** the 5 watchlisted stocks come first, marked as watchlisted, followed by the 19 highest-ranked stocks not on their watchlist. The 3rd-ranked stock appears once and keeps its rank.
3. **Given** a user with 24 watchlisted stocks, **When** they try to add another, **Then** it is refused with a clear message and their watchlist is unchanged.
4. **Given** the market is closed, **When** a signed-in user requests the list, **Then** each stock shows its last known price and the list is marked as market closed.
5. **Given** a previous close of $100.00 and a price of $97.50, **When** the list is requested, **Then** the change is -$2.50 and -2.50%.
6. **Given** a caller who is not signed in, **When** they request the list, **Then** the request is refused and no market data is returned.

---

### User Story 2 - Watch prices move live (Priority: P2)

While the market is open, a user looking at the list sees prices and changes update without refreshing.

**Why this priority**: Live prices are a core promise of the app, but they build on the list from Story 1.

**Independent Test**: Subscribe to listed symbols, feed in simulated trades, and check that the matching updates arrive and others do not.

**Acceptance Scenarios**:

1. **Given** a signed-in client, **When** it subscribes to a listed symbol, **Then** it immediately receives the latest known price, followed by updates as new trades occur.
2. **Given** a client subscribed to one symbol, **When** a different symbol trades, **Then** that client receives nothing for it.
3. **Given** a subscribed client, **When** it unsubscribes from a symbol, **Then** updates for that symbol stop.
4. **Given** a newer price has been shown, **When** an older trade for that symbol arrives late, **Then** it is discarded.
5. **Given** the live price feed is interrupted, **When** clients are connected, **Then** they are told that live prices are interrupted, and told again when they resume.

---

### User Story 3 - No stock is left without a price (Priority: P3)

Some active stocks trade rarely on the venue behind the live feed. The user still sees a price for them, delivered exactly like any other update.

**Why this priority**: It closes gaps in Story 2, and most large stocks never need it.

**Independent Test**: Simulate a listed symbol that never trades on the live feed, and check that subscribed clients receive a price marked as a fallback.

**Acceptance Scenarios**:

1. **Given** a listed symbol with no price from the live feed, **When** the waiting period passes, **Then** the backend fetches its price and sends it to subscribers in the same form as a live update.
2. **Given** a symbol showing a fallback price, **When** a newer live trade arrives, **Then** the live price replaces it.
3. **Given** a symbol with a live price, **When** an older fallback price arrives, **Then** it is discarded.

---

### User Story 4 - Trace where a price came from (Priority: P3)

A developer investigating a surprising price can tell whether it came from the live feed or the fallback, and when the trade happened.

**Why this priority**: It matters for support and debugging, but does not change what most users see.

**Independent Test**: Produce one live and one fallback price, and check that each is labelled correctly in both the list and the live updates.

**Acceptance Scenarios**:

1. **Given** any price in the list or a live update, **When** it is inspected, **Then** it states its source and the time of the trade.
2. **Given** a period of normal running, **When** the logs are reviewed, **Then** they show periodic totals per source, not one entry per price.

### Edge Cases

- **Provider unavailable when the list is requested**: the last good list is returned with the time it was computed. If there has never been one, the user gets a clear, retryable error.
- **Both price sources fail for a symbol**: the stock stays in the list with no price or change. It is never shown as zero.
- **No previous close, such as a newly listed stock**: the price is shown and the change is empty.
- **Trading halt**: the last price stays, with its original time.
- **The daily ranking returns fewer than 24 stocks**: the previous ranking is kept.
- **A watchlisted stock is not in the ranking**: it has no rank, but still has a price, change, volume and trade count.
- **A watchlisted stock has stopped trading or was delisted**: it stays in the list with its last known data, or none.
- **The backend starts before the first ranking exists**: it builds one at once from the most recent completed trading day.
- **Tied volume**: the higher trade count ranks first, then alphabetical order by symbol.
- **Subscribing to an unsupported symbol**: that symbol is rejected with an error. Other symbols in the request still work.
- **A stock leaves a user's list**, because it was unstarred or the daily ranking changed: the client is told the list changed, so it never shows a frozen price as live. Unstarring a stock adds the next-ranked stock, so the list stays at 24.
- **Slow client**: it misses intermediate prices but still ends on the latest one.
- **Half-day sessions and daylight-saving changes**: market status follows the exchange calendar, not fixed hours.

## Requirements *(mandatory)*

### Functional Requirements

**The list**

- **FR-001**: After each trading day closes, the system MUST rank the 24 most active US securities by that day's final volume, from 1 to 24. This ranking MUST NOT change until the next trading day closes, including overnight, at weekends and on holidays.
- **FR-002**: Every security in the volume ranking MUST be eligible, including ETFs and leveraged funds.
- **FR-003**: Each user MUST get one list of 24 entries: their watchlisted stocks first, in the order they were added, then the highest-ranked stocks not on their watchlist, in rank order. A stock MUST NOT appear twice.
- **FR-004**: Each entry MUST include symbol, display name, whether it is watchlisted, rank (empty if it is not in the ranking), price, price time, price source, previous close, dollar change, percent change, volume and trade count.
- **FR-005**: The list MUST state whether the market is open and when the ranking was computed.
- **FR-006**: When the daily ranking cannot be made, the system MUST keep serving the previous one with its original time.
- **FR-023**: A user's watchlist MUST hold at most 24 stocks. Adding a 25th MUST be refused with a clear error, and the watchlist MUST stay unchanged.

**Prices**

- **FR-007**: While the market is open, the price MUST be the latest known trade. While it is closed, the price MUST be the last known trade.
- **FR-008**: Previous close MUST be the closing price of the trading day before the one the shown price belongs to. On a Saturday, Friday's price is compared with Thursday's close.
- **FR-009**: Dollar change MUST be price minus previous close, and percent change MUST be that amount divided by previous close. Both MUST be empty when either input is missing.
- **FR-010**: A price MUST NOT replace one with a later trade time, whatever the source of either.

**Live updates**

- **FR-011**: Clients MUST be able to subscribe to and unsubscribe from individual symbols on the shared live connection, and MUST only receive symbols they subscribed to.
- **FR-012**: On subscribing, a client MUST immediately receive the latest known price for each accepted symbol.
- **FR-013**: Live updates MUST carry enough information for the client to show the new price and change without requesting the list again.
- **FR-014**: The system MUST tell connected clients when live prices are interrupted or restored, when the market opens or closes, and when the daily ranking changes.
- **FR-015**: A client MUST be able to subscribe to any stock in its own list. Other symbols MUST be rejected.

**Fallback**

- **FR-016**: If a listed symbol has no live price within 5 seconds of being added to the live feed, the system MUST fetch its price from the fallback source.
- **FR-017**: While a symbol still has no live price, or the live feed is interrupted, the fallback price MUST be refreshed at least every 15 seconds during market hours.
- **FR-018**: Fallback prices MUST reach subscribed clients in the same form as live prices, differing only in the stated source.

**Tracing and security**

- **FR-019**: Every price MUST record its source, either live feed or fallback, both in the list and in live updates.
- **FR-020**: The system MUST report periodic totals per source, and MUST NOT log individual prices.
- **FR-021**: Only signed-in users, including guests, MUST be able to read the list or receive updates.
- **FR-022**: Provider credentials MUST NOT appear in any response, live message, error or log.

### Key Entities

- **Active stock**: a listed stock, with symbol, display name, rank, volume and trade count for the trading day.
- **Quote**: the latest price of one symbol, with trade time, source, previous close, and dollar and percent change.
- **Ranking**: the day's 24 most active stocks in order, with the time it was made. It is shared by all users.
- **Watchlist**: the stocks one user has starred, up to 24, in the order they were added.
- **User list**: one user's 24 entries, built from their watchlist followed by the ranking.
- **Market status**: whether the US stock market is open or closed.
- **Subscription**: the symbols one connected client has asked to follow.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 95% of users see the complete list within 1 second of requesting it.
- **SC-002**: During market hours, 95% of price changes reach subscribed users within 1 second of the backend receiving them.
- **SC-003**: When the fallback source is available, every listed stock has a price within 10 seconds of joining the list.
- **SC-004**: 100% of prices shown can be traced to a source and a trade time.
- **SC-005**: Users never see a price replaced by an older one.
- **SC-006**: Users are told within 5 seconds when live prices are interrupted.
- **SC-007**: All 24 stocks in the user's list stream live at the same time, while SC-002 is still met.
- **SC-008**: No provider credential is found in any client-visible content or log during a security check.

## Assumptions

- The app has one user. Their list holds at most 24 stocks, within the provider's limit of 30 live stocks, so every listed stock can stream live. The fallback covers only stocks that have no live price yet.
- "Market open" means the regular US session. Trades outside it may still update the last known price, but the status stays closed.
- Volume and trade count are the final figures for the trading day the ranking was based on, for every entry in the list, watchlisted stocks included. They do not change during the next session.
- Ranking figures cover all US exchanges, while live prices come from a single exchange on the free data plan. Prices may therefore differ slightly from other sources.
- There is no filter beyond the ranking, so funds, leveraged products and low-priced, volatile stocks can appear.
- Nothing in this feature is stored permanently. The ranking and prices are rebuilt after a restart.

### Dependencies

- **Guest sign-in** must work before FR-021 can be met. It currently returns "not implemented".
- **The shared live connection** (`/v1/stream`) is designed in the architecture spec but not built. This feature needs at least its sign-in, subscribe, snapshot, update and status behaviour.
- **The provider connection** is not built. The free plan allows 30 live stock symbols, one live stock connection and 200 historical requests a minute, shared by all users.
- **Watchlist storage** is designed but not built. This feature reads it and adds the 24-stock cap.
- **The architecture spec** (`../specs/00-architecture.md`) must change together with this feature. It currently describes a fixed instrument list, a separate watchlist request, no watchlist cap, and a quote format with no price source or market status.

### Out of Scope

- Crypto quotes and historical charts.
- Adding and removing watchlist stocks, apart from the 24-stock cap.
- Rankings by anything other than volume, such as top gainers.
- Client screens.
- More than one user at a time, including sharing live slots between users.
