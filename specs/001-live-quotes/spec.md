# Feature 001: Live quotes over WebSocket

**Status:** Draft · **Created:** 2026-12-18 · **Updated:** 2026-12-19 · **Depends on:** `specs/00-architecture.md` (§4 layers, §7 live prices), feature 003 (access tokens), `internal/symbol` (feature 005)
**DTOs:** [`dtos.md`](./dtos.md)

## Summary

Signed-in clients subscribe to US stock symbols over our WebSocket and receive live prices. The backend subscribes to Alpaca **only for symbols a client has asked for**. The price is the **last trade**; until a symbol has traded, the quote midpoint stands in. Any symbol that has no price yet is filled in from Alpaca's REST snapshots, so a client sees a price even when the stream is quiet (for example, when the market is closed). Every quote also carries the previous close. Symbols that never get a price are reported as unavailable instead of being retried forever.

Alpaca is the only data source. Stocks only; crypto streaming is out of scope.

## Clarifications

### Session 2026-12-19

- Q: When does the backend subscribe to a symbol at Alpaca, and which symbols are allowed? → A: Only on demand: nothing is subscribed until a client subscribes. The symbol is subscribed as the client sent it, checked for format only by the shared symbol package (no lookup of whether it exists). Symbols are reference-counted across clients: subscribed at Alpaca on the first client, unsubscribed after the last one leaves. This replaces `00-architecture.md` §7.1's fixed list.
- Q: Where does a stock's price come from? → A: Subscribe to Alpaca trades **and** quotes for each symbol. The price is the last trade. Until the symbol's first trade arrives, use the quote midpoint (one side 0 → the other side; both 0 → no price). Each update says `basis` `"trade"` | `"quote"` and `source` `"ws"` | `"api"`.
- Q: How are symbols without a price filled in, and where does the previous close come from? → A: Every 2 seconds, for subscribed symbols without a price, make one batched `GET /v2/stocks/snapshots?symbols=…&feed=iex` (no call when nothing is missing). Price from `latestTrade`, else the `latestQuote` midpoint; `previousClose` from `prevDailyBar.c`. `previousClose` is also filled once per symbol at its first subscription, so every Quote can carry it.
- Q: What happens to symbols that never get a price? → A: After 5 backfill attempts with no price, the symbol is marked unavailable, `{"type":"unavailable","symbols":[…]}` is sent once to its subscribers, and it is not polled again until a client subscribes to it again. A symbol Alpaca rejects in a subscription is marked unavailable immediately. Non-stocks (e.g. `BTCUSD`) and unknown symbols end up unavailable this way.
- Q: How does a client authenticate, and what happens when its access token expires? → A: The first client message must be `{"type":"auth","token":…}` within 5 seconds, verified like REST routes (feature 003). Before the token expires, the app sends a new `auth` message with a fresh token on the same socket. If the token expires without one, the server sends `{"type":"error","code":"token_expired"}` and closes the socket.
- Q: Which markets does the stream cover? → A: Stocks only for now; crypto streaming is out of scope.

## User scenarios

### Story 1: Live prices for subscribed symbols (P1)

A signed-in client subscribes to symbols and receives a price update every time Alpaca sends a new trade (or, before the first trade, a new quote) for them.

**Acceptance**
1. **Given** no client is subscribed, **when** the backend runs, **then** it holds no Alpaca symbol subscriptions.
2. **Given** a client subscribes to `AAPL`, **when** Alpaca sends an `AAPL` trade, **then** the client receives a Quote with the trade price, `basis: "trade"` and `source: "ws"`.
3. **Given** a client subscribes to `AAPL` and no trade has arrived yet, **when** Alpaca sends an `AAPL` quote, **then** the client receives the midpoint with `basis: "quote"`; **once** a trade arrives, later quotes no longer change the price.
4. **Given** two clients subscribe to `AAPL`, **then** the backend subscribes to `AAPL` trades on Alpaca once (quotes only while a client asks for them, feature 006), and both clients receive each update.
5. **Given** the last client subscribed to `AAPL` unsubscribes or disconnects, **then** the backend unsubscribes `AAPL` on Alpaca.

### Story 2: A price even when the stream is quiet (P1)

If a subscribed symbol has no price yet, the backend fetches it from Alpaca's snapshots and sends it to clients, with the previous close.

**Acceptance**
1. **Given** a client subscribes to `AAPL` and no stream trade or quote arrives, **then** within about 2 seconds the backend fetches `AAPL` from `snapshots` and the client receives it with `source: "api"`, `basis: "trade"` (from `latestTrade`) and `previousClose` set.
2. **Given** every subscribed symbol has a price, **then** the backfill run makes no REST call.
3. **Given** five symbols are missing a price, **then** the backend fetches all five in **one** request.
4. **Given** a symbol gets its first price from the stream before any backfill run, **then** its `previousClose` is still fetched once, and later Quotes carry it.

### Story 3: Clients know when prices may be stale (P2)

**Acceptance**
1. **Given** the Alpaca connection drops, **then** clients receive `status: "reconnecting"`; after it reconnects and resubscribes, they receive `status: "live"`.

### Story 4: Symbols that will never have a price (P2)

**Acceptance**
1. **Given** a client subscribes to `BTCUSD` or an unknown symbol, **when** 5 backfill runs return no price for it, **then** its subscribers receive `{"type":"unavailable","symbols":["BTCUSD"]}` once and the backend stops polling it.
2. **Given** a symbol is unavailable, **when** any client subscribes to it again, **then** polling restarts with a fresh count of 5.
3. **Given** Alpaca rejects a symbol in a subscription, **then** its subscribers receive `unavailable` for it immediately.

### Story 5: Only signed-in clients, for as long as their token is valid (P1)

**Acceptance**
1. **Given** a client connects, **when** it sends no valid `auth` message within 5 seconds, **then** the server closes the socket.
2. **Given** an authenticated client, **when** it sends a new `auth` message with a fresh token before the old one expires, **then** the socket stays open and its subscriptions are unchanged.
3. **Given** an authenticated client, **when** its token expires and no fresh token has arrived, **then** it receives `{"type":"error","code":"token_expired"}` and the socket is closed.

## Requirements

### Upstream (Alpaca stream)
- **FR-001** Connect to `wss://stream.data.alpaca.markets/v2/iex` when the **first** client subscription arrives, not at startup.
- **FR-002** On connect, send `{"action":"auth","key":ALPACA_API_KEY,"secret":ALPACA_SECRET_KEY}` (keys read from `.env`), and wait for `authenticated` before subscribing. Alpaca drops connections that don't authenticate within 10 seconds.
- **FR-003** Keep one reference count per symbol across all clients. Subscribe to a symbol's `trades` on Alpaca when its count goes from 0 to 1; unsubscribe when it goes from 1 to 0. *(Amended by feature 006, 2026-12-20: `quotes` is a separate opt-in channel with its own count, for live bid and ask.)* Nothing is subscribed while no client is subscribed (this replaces `00-architecture.md` §7.1's fixed list).
- **FR-004** *(Amended by feature 006, 2026-12-20.)* Never hold more than **30 upstream subscriptions** (the free-plan limit, counted per symbol per channel): a symbol's prices use 1 (`trades`), its quotes 1 (`quotes`), its candles 3 (`bars`, `updatedBars`, `dailyBars`), each charged once across all clients. A subscribe is admitted symbol by symbol in message order. Quotes and candles that don't fit are refused with `symbol_limit` and their channel; prices that don't fit are accepted and priced from the snapshots backfill on every run, and move to the stream, first come first served, when room frees. With prices only, 30 symbols stream. See [`006-live-bars/research.md`](../006-live-bars/research.md) R2.
- **FR-005** Alpaca sends arrays of messages. Handle each element by its `T`: `t` (trade), `q` (quote), `success`, `subscription`, `error`.
- **FR-006** Reading from Alpaca never waits on sending to clients (§7.1).
- **FR-007** On disconnect, reconnect with exponential backoff and jitter, re-authenticate, and resubscribe the current symbol set.
- **FR-008** Error handling by code:

  | Alpaca code | Action |
  |---|---|
  | 402 auth failed | Log (without the key), send `status: "unavailable"`, don't retry until restart |
  | 405 symbol limit | Treat as `symbol_limit` for the requesting client |
  | 406 connection limit | Retry with backoff; clients see `reconnecting` |
  | An error rejecting specific symbols in a subscription | Mark those symbols unavailable (FR-018) |
  | Others | Log, reconnect with backoff |
- **FR-009** Crypto symbols are never subscribed on the crypto stream. A crypto symbol sent by a client is treated like any other stock symbol, and ends up unavailable (FR-018).

### Price map and backfill
- **FR-010** Keep a map of `symbol → price state` for every symbol that has at least one subscriber. An entry is created **without a price** at subscription time, and removed when the symbol's count reaches 0.
- **FR-011** The price is the **last trade** price (`basis: "trade"`). Until the symbol's first trade arrives, the price is the quote **midpoint** of bid and ask (`basis: "quote"`): if one side is `0`, use the other side; if both are `0`, the quote carries no price and the entry stays missing. Once a symbol has a trade-based price, quotes update `bid` and `ask` only, never the price.
- **FR-012** Every update records its **source**: `ws` (stream) or `api` (REST backfill), and its **basis**: `trade` or `quote`.
- **FR-013** Drop any update whose Alpaca timestamp `t` is older than the one already stored for the same basis on that symbol, whatever its source.
- **FR-014** Every **2 seconds**, collect the symbols in the map that need a snapshot: those with no price that are not unavailable, plus those whose `previousClose` has not been fetched yet (FR-017).
  - If none, the run does nothing (no REST call).
  - Otherwise make **one** request: `GET https://data.alpaca.markets/v2/stocks/snapshots?symbols=<comma-separated>&feed=iex`.
- **FR-015** From a snapshot, the price is `latestTrade.p` (`basis: "trade"`, `asOf` = `latestTrade.t`); without a `latestTrade`, the `latestQuote` midpoint under FR-011's rules (`basis: "quote"`). Prices from the backfill are stored with `source: "api"` and sent to subscribed clients exactly like stream prices, subject to FR-013.
- **FR-016** A symbol missing from the snapshot response stays missing and is tried again on the next run. A failed request (non-2xx or timeout) is logged and retried on the next run; it does not count as an attempt under FR-018.
- **FR-017** `previousClose` is `prevDailyBar.c` from a snapshot. It is fetched once per symbol at its first subscription (through the next backfill run, FR-014), kept while the symbol has subscribers, and included in every Quote for that symbol. A symbol whose snapshot has no `prevDailyBar` keeps `previousClose: null` and is not asked again for it.
- **FR-018** A symbol whose price is still missing after **5** completed backfill runs that included it is marked **unavailable**: its subscribers receive `{"type":"unavailable","symbols":[…]}` once (symbols marked in the same run share one message), and it is left out of backfill runs. A symbol Alpaca rejects in a subscription is marked unavailable at once. A later `subscribe` from any client clears the mark and restarts the count at 5. If a stream price arrives for an unavailable symbol, it is no longer unavailable and the price is sent as usual.

### Client WebSocket: `/v1/stream`
Messages follow `00-architecture.md` §7.2. This feature uses the subset below.

- **FR-020** Client → server: `auth`, `subscribe`, `unsubscribe`.
- **FR-021** Server → client: `ready`, `snapshot`, `quotes`, `status`, `unavailable`, `error`.
- **FR-022** After a `subscribe`, the server replies with a `snapshot` holding the current quote of every requested symbol that has a price. Symbols without one arrive later through `quotes` (or `unavailable`). An already unavailable symbol in the request restarts polling (FR-018).
- **FR-023** The server keeps only the latest quote per symbol per client and sends at most one `quotes` batch every **100 ms**.
- **FR-024** A client only receives quotes and `unavailable` messages for symbols it is subscribed to.
- **FR-025** A client disconnecting counts as unsubscribing from all its symbols.
- **FR-026** Invalid messages get `error` with code `bad_request`; the connection stays open. A symbol that fails the shared symbol format check (1 to 15 letters, digits, `.` or `-`) is refused with `invalid_symbol` and the other symbols in the message are still processed. Symbols are upper-cased and not checked for existence.
- **FR-027** Keys, tokens and raw Alpaca messages are never sent to clients or written to logs.
- **FR-028** The first client message must be `{"type":"auth","token":…}` and arrive within **5 seconds** of connecting. The token is verified exactly as on REST routes (feature 003's access-token verifier). On success the server sends `ready`. A missing, late, invalid or expired token gets `error` with code `unauthorized` and the socket is closed. Any other message before `ready` is treated the same way.
- **FR-029** After `ready`, the client may send another `auth` message with a fresh token at any time; when it verifies, the connection's expiry moves to the new token's expiry and its subscriptions are unchanged. A fresh token that fails verification gets `unauthorized` and the socket is closed.
- **FR-030** When the connection's current token expires with no fresh one received, the server sends `{"type":"error","code":"token_expired"}` and closes the socket. Closing follows FR-025.

## Edge cases
- A client subscribes to a symbol it's already subscribed to: no change, but it still gets a `snapshot`.
- A client unsubscribes from a symbol it never subscribed to: ignored.
- Unknown symbol, or a crypto symbol such as `BTCUSD`: Alpaca's snapshots leave it out, so it stays missing; after 5 runs it is unavailable (FR-018).
- A symbol trades only before its first backfill run: it has a price from the stream, and the next run still fetches it once for `previousClose` (FR-014, FR-017).
- Every client leaves: all upstream symbols are unsubscribed; the connection stays open.
- The backfill and a stream update arrive together: the newer `t` for the same basis wins (FR-013); a trade-based price is never replaced by a quote midpoint (FR-011).
- The token expires while a batch is pending: `token_expired` is sent and the socket closed; the batch is dropped.

## Success criteria
- **SC-001** With no clients subscribed, Alpaca's `subscription` response lists no trade or quote symbols.
- **SC-002** Outside market hours, a newly subscribed symbol reaches the client within 3 seconds, with `source: "api"` and `previousClose` set.
- **SC-003** When every subscribed symbol has a price and a fetched `previousClose`, the backend makes zero `snapshots` calls.
- **SC-004** Ten clients subscribed to the same symbol produce one upstream subscription.
- **SC-005** A symbol that never gets a price costs at most 5 backfill inclusions before its subscribers are told it is unavailable (about 10 seconds).
- **SC-006** A connection with no valid `auth` message is closed within 5 seconds; a connection whose token expires without a fresh one is closed at expiry, after `token_expired`.

## Out of scope
- Change values (absolute or percent) computed on the server; clients derive them from `price` and `previousClose`.
- Crypto streaming (Alpaca's separate crypto stream, §6.1).
- Choosing which symbols to show; the client decides what to subscribe to.

## Open questions
1. **Upstream connection with no subscribers:** this spec keeps it open once opened. Closing it after an idle period would save a connection, at the cost of reconnecting later.
2. **"No price" means never received.** A symbol whose last price is old is not refetched. If old prices should be refreshed too, define how old counts as stale.
