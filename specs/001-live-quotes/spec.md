# Feature 001: Live quotes over WebSocket

**Status:** Draft · **Created:** 2026-12-18 · **Depends on:** `specs/00-architecture.md` (§4 layers, §7 live prices)
**DTOs:** [`dtos.md`](./dtos.md)

## Summary

Clients subscribe to symbols over our WebSocket and receive live prices. The backend subscribes to Alpaca **only for symbols a client has asked for**, and fills in any symbol that has no price yet from Alpaca's REST API, so a client sees a price even when the stream is quiet (for example, when the market is closed).

Alpaca is the only data source.

## User scenarios

### Story 1: Live prices for subscribed symbols (P1)

A client subscribes to symbols and receives a price update every time Alpaca sends a new quote for them.

**Acceptance**
1. **Given** no client is subscribed, **when** the backend runs, **then** it holds no Alpaca symbol subscriptions.
2. **Given** a client subscribes to `AAPL`, **when** Alpaca sends an `AAPL` quote, **then** the client receives it with `source: "ws"`.
3. **Given** two clients subscribe to `AAPL`, **then** the backend subscribes to `AAPL` on Alpaca once, and both clients receive each update.
4. **Given** the last client subscribed to `AAPL` unsubscribes or disconnects, **then** the backend unsubscribes `AAPL` on Alpaca.

### Story 2: A price even when the stream is quiet (P1)

If a subscribed symbol has no price yet, the backend fetches it from Alpaca's REST API and sends it to clients.

**Acceptance**
1. **Given** a client subscribes to `AAPL` and no stream quote arrives, **then** within about 2 seconds the backend fetches `AAPL` from `quotes/latest` and the client receives it with `source: "api"`.
2. **Given** every subscribed symbol has a price, **then** the backfill run makes no REST call.
3. **Given** five symbols are missing a price, **then** the backend fetches all five in **one** request.

### Story 3: Clients know when prices may be stale (P2)

**Acceptance**
1. **Given** the Alpaca connection drops, **then** clients receive `status: "reconnecting"`; after it reconnects and resubscribes, they receive `status: "live"`.

## Requirements

### Upstream (Alpaca stream)
- **FR-001** Connect to `wss://stream.data.alpaca.markets/v2/iex` when the **first** client subscription arrives, not at startup.
- **FR-002** On connect, send `{"action":"auth","key":ALPACA_API_KEY,"secret":ALPACA_SECRET_KEY}` (keys read from `.env`), and wait for `authenticated` before subscribing. Alpaca drops connections that don't authenticate within 10 seconds.
- **FR-003** Keep one reference count per symbol across all clients. Subscribe to a symbol's `quotes` on Alpaca when its count goes from 0 to 1; unsubscribe when it goes from 1 to 0.
- **FR-004** Never hold more than 30 distinct upstream symbols (the free-plan limit). A client subscription that would exceed it is refused for those symbols with error `symbol_limit`.
- **FR-005** Alpaca sends arrays of messages. Handle each element by its `T`: `q` (quote), `success`, `subscription`, `error`.
- **FR-006** Reading from Alpaca never waits on sending to clients (§7.1).
- **FR-007** On disconnect, reconnect with exponential backoff and jitter, re-authenticate, and resubscribe the current symbol set.
- **FR-008** Error handling by code:

  | Alpaca code | Action |
  |---|---|
  | 402 auth failed | Log (without the key), send `status: "unavailable"`, don't retry until restart |
  | 405 symbol limit | Treat as `symbol_limit` for the requesting client |
  | 406 connection limit | Retry with backoff; clients see `reconnecting` |
  | Others | Log, reconnect with backoff |

### Price map and backfill
- **FR-010** Keep a map of `symbol → price state` for every symbol that has at least one subscriber. An entry is created **without a price** at subscription time, and removed when the symbol's count reaches 0.
- **FR-011** Price from a quote: the **midpoint** of bid and ask. If one side is `0`, use the other side. If both are `0`, the quote carries no price and the entry stays missing.
- **FR-012** Every update records its **source**: `ws` (stream) or `api` (REST backfill).
- **FR-013** Drop any update whose Alpaca timestamp `t` is older than the one already stored for that symbol, whatever its source.
- **FR-014** Every **2 seconds**, collect the symbols in the map with no price.
  - If none, the run does nothing (no REST call).
  - Otherwise make **one** request: `GET https://data.alpaca.markets/v2/stocks/quotes/latest?symbols=<missing, comma-separated>&feed=iex`.
- **FR-015** Prices from the backfill are stored with `source: "api"` and sent to subscribed clients exactly like stream prices.
- **FR-016** A symbol missing from the REST response stays missing and is tried again on the next run. A failed request (non-2xx or timeout) is logged and retried on the next run.

### Client WebSocket: `/v1/stream`
Messages follow `00-architecture.md` §7.2. This feature uses the subset below.

- **FR-020** Client → server: `auth`, `subscribe`, `unsubscribe`.
- **FR-021** Server → client: `ready`, `snapshot`, `quotes`, `status`, `error`.
- **FR-022** After a `subscribe`, the server replies with a `snapshot` holding the current quote of every requested symbol that has a price. Symbols without one arrive later through `quotes`.
- **FR-023** The server keeps only the latest quote per symbol per client and sends at most one `quotes` batch every **100 ms**.
- **FR-024** A client only receives quotes for symbols it is subscribed to.
- **FR-025** A client disconnecting counts as unsubscribing from all its symbols.
- **FR-026** Invalid messages get `error` with code `bad_request`; the connection stays open.
- **FR-027** Keys, tokens and raw Alpaca messages are never sent to clients or written to logs.

## Edge cases
- A client subscribes to a symbol it's already subscribed to: no change, but it still gets a `snapshot`.
- A client unsubscribes from a symbol it never subscribed to: ignored.
- Unknown symbol: Alpaca returns no quote for it, so it stays missing and is retried every 2 seconds. See open question 3.
- Every client leaves: all upstream symbols are unsubscribed; the connection stays open.
- The backfill and a stream quote arrive together: the newer `t` wins (FR-013).

## Success criteria
- **SC-001** With no clients subscribed, Alpaca's `subscription` response lists no quote symbols.
- **SC-002** Outside market hours, a newly subscribed symbol reaches the client within 3 seconds, with `source: "api"`.
- **SC-003** When every subscribed symbol has a price, the backend makes zero `quotes/latest` calls.
- **SC-004** Ten clients subscribed to the same symbol produce one upstream subscription.

## Out of scope
- Previous close and change values (`previousClose` stays `null`); not covered by any feature yet.
- Crypto (separate stream, §6.1).
- Choosing which symbols to show; the client decides what to subscribe to.

## Open questions
1. **[NEEDS CLARIFICATION] Price for stocks.** §7.1 of the architecture spec says stocks use the **last trade**, because outside market hours bid and ask can be far apart (AAPL 310.12 / 343.10 against 326.52). This feature uses **quotes** as you asked, so the price is the midpoint (FR-011). Either keep the midpoint and update §7.1, or subscribe to `trades` as well and use quotes only as the fallback.
2. **[NEEDS CLARIFICATION] Client auth.** §7.2 requires `{"type":"auth","token":…}` first, but guest tokens (§5) aren't built yet. Options: build this feature with auth required and test with a fixed dev token, or ship the stream without auth until §5 lands.
3. **[NEEDS CLARIFICATION] Symbols that never get a price** (unknown or untraded on IEX) are retried every 2 seconds forever. Suggested: after 5 empty attempts, mark the symbol `unavailable`, tell the client, and stop retrying until it is resubscribed.
4. **Upstream connection with no subscribers:** this spec keeps it open once opened. Closing it after an idle period would save a connection, at the cost of reconnecting later.
5. **"No price" means never received.** A symbol whose last price is old is not refetched. If old prices should be refreshed too, define how old counts as stale.
