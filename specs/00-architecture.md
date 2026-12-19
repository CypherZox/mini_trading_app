# 00: Architecture

Covers the boundaries and contracts every feature shares. Feature behaviour lives in specs 01 to 04.

Status labels: **Built** (in the repo), **Decided** (agreed, not built), **Proposed** (needs a review before it is built).

## 1. Goal

A small trading app with a live stock list, a stock detail screen with a historical chart, and a per-user watchlist. It runs on iOS, Android and web.

**Out of scope:** placing orders, portfolios, real login, push notifications.

## 2. System

```
Alpaca REST ──┐                        ┌── REST ──┐
              ├──> backend-service ────┤          ├──> mini-trading-fe
Alpaca WS ────┘          │             └── one WS ┘
                      Postgres
```

- **The client talks only to `backend-service`.** This keeps provider keys off devices and gives one place to trace a request. (Decided)
- **Alpaca is the only market data provider.** (Decided)
- **Postgres stores users and watchlists only.** Alpaca watchlists belong to our single Alpaca account, so they can't hold per-user data. (Decided)

## 3. Decisions

| Area | Choice | Reason |
|---|---|---|
| Client | Expo, React Native, TypeScript (strict) | One codebase for three platforms |
| Server state | TanStack Query | Caching, retries and optimistic updates |
| Live state | Zustand | One small, high-frequency store that the socket can write to from outside React |
| Chart | TradingView Lightweight Charts | Free, accepts our own data; attribution required |
| Backend | Go, `net/http` router | The standard router covers our needs |
| DI | Uber Fx | Feature modules, lifecycle hooks, works with Zap |
| Logging | Zap, JSON | Structured logs |
| Mocks | `mockgen` | Generated from layer interfaces |
| Observability | Sentry | Links client and server traces |

## 4. Backend

### 4.1 Layers (Decided)

```
handler  ─┐
          ├──> service ──> repository ──> Postgres or SDK
consumer ─┘
```

| Layer | Does | Must not |
|---|---|---|
| Handler | Decode, validate shape, call service, encode | Contain business logic |
| Consumer | Receive a message, call service | Contain business logic |
| Service | Business rules | Know about HTTP, SQL or Alpaca types |
| Repository | Read and write data, map it to our models | Contain business rules |

- Each layer is an exported interface, a private struct, and a `NewX(deps...) X` constructor.
- Each feature exposes one Fx `Module`, registered in `internal/app/app.go`.
- `pkg/` never imports from `services/`.
- Calls to another service go through a client in `sdk/`.
- Tests cover complex logic, consumers and handlers.

### 4.2 Middleware

- **Every route (Built):** request ID, logging, panic recovery, in that order.
- **Per route (Built):** each route composes its own chain with `middleware.Chain`.
- **Still to add (Decided):** CORS, auth, Sentry tracing.

### 4.3 Scaling

- A new consumer, such as Kafka, is another entry point into the existing services.
- **Run one replica for now.** Alpaca limits stream connections, and each replica would open its own. To scale out, move price ingestion into its own service that publishes to a broker, with replicas consuming from it.
- Rate limits are counted per replica. More than one replica needs a shared store or limiting at the ingress.

## 5. Guest authentication

No token is bundled in the app. Each install gets its own at runtime.

1. On first launch the app calls `POST /v1/auth/guest`. (Decided; the route returns `501` until Postgres is set up)
2. The backend creates a user and returns a signed, expiring token. (Decided)
3. The app sends `Authorization: Bearer <token>` on REST calls. (Decided)
4. The token is stored with `expo-secure-store` on mobile. Web needs separate storage, as `expo-secure-store` doesn't support it. (Decided; web storage is open)

**Lifetime (Proposed):** 90 days. The app renews through `POST /v1/auth/refresh` once less than half remains. An expired token means a new guest with an empty watchlist.

**What this doesn't do:** it identifies a user but doesn't prove the caller is our app, since anyone can request a token. Rate limiting slows abuse. Production would add app attestation or a real login.

### Rate limiting (Built)

- Applies to `POST /v1/auth/guest`, per client IP. Default: 10 per minute with a burst of 10.
- Over the limit returns `429` with `Retry-After` in seconds.
- `X-Forwarded-For` is believed only when the peer is in `TRUSTED_PROXIES`. **This must be set when deploying behind a proxy**, or all clients share the proxy's limit.
- IPv6 clients are grouped by `/64`.
- People behind one office or mobile-carrier IP share a limit, so it shouldn't be set too low.

## 6. REST contract

| Method and path | Auth | Source | Status |
|---|---|---|---|
| `GET /healthz` | No | none | Built |
| `POST /v1/auth/guest` | No, rate limited | Postgres | Decided |
| `POST /v1/auth/refresh` | Yes | Postgres | Proposed |
| `GET /v1/instruments` | Yes | Postgres watchlist + Alpaca screener; contract: [`002-home-list/contracts/instruments.openapi.yaml`](002-home-list/contracts/instruments.openapi.yaml) | Built |
| `GET /v1/instruments/{symbol}` | Yes | Alpaca | Decided |
| `GET /v1/instruments/{symbol}/bars` | Yes | Alpaca assets, bars and calendar; contract: [`005-price-history/contracts/bars.openapi.yaml`](005-price-history/contracts/bars.openapi.yaml) | Built |
| `GET /v1/watchlist` | Yes | Postgres; contract: [`004-watchlist/contracts/watchlist.openapi.yaml`](004-watchlist/contracts/watchlist.openapi.yaml) | Built |
| `PUT /v1/watchlist/{symbol}` | Yes | Postgres; `400 invalid_symbol`, `409 watchlist_full` (at most 24) | Built |
| `DELETE /v1/watchlist/{symbol}` | Yes | Postgres; `400 invalid_symbol` | Built |

`PUT` and `DELETE` are idempotent, so the client can retry them safely. All three watchlist routes return the whole watchlist after the request, newest added first, so the app replaces its copy in one step. Symbols are 1 to 15 letters, digits, `.` or `-`, stored upper-case; only the format is checked.

**Errors (Built).** Every error has this shape, and every response has an `X-Request-ID` header:

```json
{ "error": { "code": "rate_limited", "message": "Too many requests. Try again shortly.", "requestId": "5GQ3..." } }
```

Clients branch on `code`, never on `message`. Watchlist codes (Built): `invalid_symbol` (400) and `watchlist_full` (409). Bars codes (Built): `invalid_symbol`, `invalid_query`, `invalid_period`, `invalid_resolution`, `invalid_window`, `window_too_large` (400); `market_data_busy` and `market_data_unavailable` (503, with `Retry-After`).

**Symbols (Decided).** Crypto pairs use Alpaca's no-separator form (`BTCUSD`), so no slash ever appears in a URL path. The server asks Alpaca's assets endpoint whether a symbol is a stock or crypto; the asset's own pair name (`BTC/USD`) is used only inside `sdk/alpaca` for crypto bars. Stock tickers such as `BRK.B` are unchanged.

**Chart periods (Decided).** Send a `period`, or a `resolution` with `from` and `to` (Unix seconds) to scroll back. See [`005-price-history/research.md`](005-price-history/research.md) R3–R8.

| Period | Alpaca timeframe |
|---|---|
| 1D | 5Min |
| 1W | 30Min |
| 1M | 1Hour |
| 3M, 1Y | 1Day |
| 5Y | 1Week |

Stock requests always send:

- `feed=iex`. The default is `sip`, where the free plan can't read the latest 15 minutes.
- `adjustment=split`. The default is `raw`, which shows a stock split as a price crash on long charts.
- An explicit `start`. The default is the current day, which is empty before the market opens; 1D shows the last session.

Responses are paginated, so follow `next_page_token` until it is null (at most 10 pages).

- Stock 1D is the latest session that has started, pre-market to after-hours; 1W the five latest. Sessions come from the exchange calendar, so weekends, holidays and early closes are handled. Crypto 1D and 1W are the trailing 24 hours and 7 days.
- 1M, 3M, 1Y and 5Y are trailing calendar months.
- An explicit stock window that lies entirely in a closed period moves back to end when the previous session ends, keeping its length. Crypto windows never move.
- Windows are rounded out to whole bars: stock days and weeks on New York midnight (weeks from Monday), crypto on UTC midnight. The response reports the window actually used.
- A window over 2,000 bars is refused. Results are kept in memory for 1 hour per symbol, resolution and window; on an Alpaca failure a kept copy is served.

### 6.1 Alpaca endpoints

Two hosts: market data is on `data.alpaca.markets` (`ALPACA_DATA_URL`), and assets, the clock and the calendar are on the trading host (`ALPACA_TRADING_URL`, default `paper-api.alpaca.markets` for paper keys).

| Need | Stocks | Crypto |
|---|---|---|
| Name, exchange | `GET /v2/assets/{symbol}` | same |
| Market open or closed | `GET /v2/clock` | always open |
| Price, previous close | `GET /v2/stocks/snapshots` | `GET /v1beta3/crypto/us/snapshots` |
| History | `GET /v2/stocks/bars` | `GET /v1beta3/crypto/us/bars` |
| Trading sessions | `GET /v3/calendar/XNYS` | n/a |
| Live | `/v2/iex` stream | `/v1beta3/crypto/us` stream |
| Most active (home list) | `GET /v1beta1/screener/stocks/most-actives?by=volume&top=24` | n/a |

- The free plan allows 200 historical calls a minute across all users, so the backend caches responses.
- Stock snapshots are keyed by symbol at the top level. Crypto snapshots are nested under `snapshots`.
- Asset names are formal (`Apple Inc. Common Stock`), so our instrument list holds its own display names.
- The assets endpoint accepts `BTCUSD` and answers with `symbol: "BTC/USD"`; crypto bars accept only `BTC/USD`. Crypto bars need the API keys too.
- Bars `end` is inclusive, so the backend drops a bar starting exactly at the window's end.
- A 429 carries `X-RateLimit-Reset` (Unix seconds), not `Retry-After`.
- The v3 calendar always has `date`, `core_start` and `core_end`; pre-market and after-hours times can be missing, in which case the core times are used.

## 7. Live prices

### 7.1 Upstream (Built: stocks)

Feature 001 ([`001-live-quotes`](001-live-quotes/plan.md)). Stocks only; crypto streaming is out of scope for now.

- **On demand.** Nothing is subscribed until a client subscribes to a symbol, and the backend doesn't connect to Alpaca before then. Symbols are reference-counted across clients: subscribed at Alpaca on the first client, unsubscribed after the last one leaves. The connection then stays open.
- **Trades and quotes** are subscribed for each symbol on the IEX stream, one subscribe or unsubscribe request at a time.
- **15 symbols at once, shared by every user.** The free plan's limit of 30 counts each symbol once per channel; 16 symbols on both channels got error `405` (checked 2026-12-19, [research R2](001-live-quotes/research.md)). Past 15, a client gets `symbol_limit` for the extra symbols, so the app should subscribe only to the rows on screen.
- **One stream connection per Alpaca account.** A second server, a laptop running `make run`, or an Insomnia stream on the same keys gets error `406` on whichever connects second. Local development should use the `FAKEPACA` test stream (it runs at all hours; development only) or a separate account while the deployed backend is running.
- **Reading never waits on clients.** The read loop only updates the in-memory price and each client's latest-quote map; Alpaca disconnects slow readers.
- **Reconnect** with full-jitter backoff (a random delay under a cap that doubles from 1 s to 60 s), re-authenticate, resubscribe the whole set. Clients get `status: reconnecting`, then `live`. Error `402` (bad keys) stops retrying: `status: unavailable` until a restart.

**Where the price comes from:**

| Market | Price | Why |
|---|---|---|
| Stocks | Last trade; before the first trade, the quote midpoint (one side 0 → the other side; both 0 → no price) | Outside market hours the bid and ask are too far apart. AAPL showed 310.12 / 343.10 against a last trade of 326.52 |
| Crypto (not streamed yet) | Midpoint of bid and ask | Trades are too rare on Alpaca's venue. ETH's last trade was 31 minutes old while its quote was 2 seconds old |

Figures checked on 2026-12-17 at 11:56 UTC. Alpaca's own crypto bars also use quote midpoints, so charts and live prices agree.

- A trade older than the current price is dropped. A trade at the same or a newer time replaces a quote-based price; a quote never replaces a trade-based price, but always updates bid and ask unless it is older than the last quote.
- **Snapshots backfill.** Every 2 s (`QUOTE_BACKFILL_INTERVAL`), subscribed symbols with no price, or whose previous close isn't known yet, are filled with one `GET /v2/stocks/snapshots?symbols=…&feed=iex` call: `latestTrade`, then `latestQuote`, and `prevDailyBar.c` as the previous close. No call when nothing is missing, so at most 30 calls a minute of the 200 allowed.
- **Unavailable symbols.** A symbol still without a price after 5 completed backfill runs (a failed call doesn't count) is reported once as `unavailable` and no longer polled until a client subscribes to it again. Alpaca's stream accepts unknown, crypto and malformed symbols without an error, so they end up here.

### 7.2 Client WebSocket: `/v1/stream` (Built)

Contract: [`001-live-quotes/contracts/stream.asyncapi.yaml`](001-live-quotes/contracts/stream.asyncapi.yaml).

Browsers can't set an `Authorization` header on a WebSocket, so the token is the first message. It never goes in the URL, where it could be logged. A connection that doesn't authenticate within 5 seconds gets `unauthorized` and is closed. Before the access token expires, the app sends a new `auth` with a fresh token on the same socket; a token for a different user is refused. If the token expires without one, the server sends `token_expired` and closes.

| Direction | Message |
|---|---|
| Client | `{"type":"auth","token":"..."}`: first, and again with each fresh token |
| Client | `{"type":"subscribe","symbols":["AAPL"]}`: up to 30 symbols |
| Client | `{"type":"unsubscribe","symbols":["AAPL"]}`: no reply |
| Server | `{"type":"ready"}` after the first valid auth, followed by `status` when the upstream isn't live |
| Server | `{"type":"snapshot","data":[Quote]}` after each subscribe: the requested symbols that have a price |
| Server | `{"type":"quotes","data":[Quote]}` |
| Server | `{"type":"status","upstream":"live"}`, `"reconnecting"` or `"unavailable"` |
| Server | `{"type":"unavailable","symbols":["BTCUSD"]}`: these will get no price; sent once until subscribed again |
| Server | `{"type":"error","code":"...","message":"...","symbols":[...]}` |

```ts
type Quote = {
  symbol: string;
  price: number;                // last trade; before the first trade, the quote midpoint
  basis: "trade" | "quote";     // which of the two `price` is
  bid: number | null;           // latest bid; null when none
  ask: number | null;
  previousClose: number | null; // previous session's close; null until known
  asOf: number;                 // ms since epoch, Alpaca's time of the trade or quote behind `price`
  sentAt: number;               // ms since epoch, when our backend sent it
  source: "ws" | "api";         // the stream, or the snapshots backfill
};
```

| Error code | Meaning | Socket |
|---|---|---|
| `bad_request` | Malformed JSON, unknown `type`, no symbols or more than 30 | Stays open |
| `invalid_symbol` | Symbols that fail the format check, listed in `symbols`; the rest of the message is still processed | Stays open |
| `symbol_limit` | The 15-symbol upstream limit is reached; the refused symbols are in `symbols` | Stays open |
| `unauthorized` | Missing, late, invalid or another user's token, or a message before auth | Closed, 1008 |
| `token_expired` | The token expired without a fresh one | Closed, 1008 |

Other closes: `1008 slow_client` when a client can't keep up (its write takes over 5 s or 16 control messages are waiting), `1009` for a message over 4,096 bytes, `1001` when the server stops. A browser `Origin` must be the server's host or listed in `ALLOWED_ORIGINS`; native apps send none and need no setting.

The server keeps only the latest quote per symbol and sends at most one batch every 100 ms per client. A slow client therefore misses intermediate prices but never builds up a backlog, and never delays other clients.

### 7.3 Client handling (Decided)

1. The socket layer is plain TypeScript and never imports React.
2. Incoming quotes go into a buffer that keeps the latest per symbol.
3. The buffer is flushed into Zustand at most once per `requestAnimationFrame`.
4. List data is an array of symbols. Each row subscribes to its own quote through `useLiveQuote(symbol)`.
5. The socket closes in the background and reconnects in the foreground.

### 7.4 Joining chart history to live prices (Decided)

Start buffering ticks, request history, then apply buffered ticks newer than the last bar. This avoids a gap between the two.

## 8. Client state ownership (Decided)

| State | Owner | Persisted |
|---|---|---|
| Instruments, bars | TanStack Query | No |
| Watchlist (array of symbols) | TanStack Query | Yes |
| Live quotes, connection status | Zustand | No, old prices could look live |
| Guest token | Secure storage | Yes |

## 9. Data model (Proposed)

```
users            id uuid PK, created_at timestamptz
watchlist_items  user_id uuid FK -> users, symbol text, created_at timestamptz
                 PK (user_id, symbol)
```

The composite key makes adding the same symbol twice harmless.

**`users` and `watchlist_items` are Built** (migrations `000001` and `000002`). A watchlist holds at most 24 symbols. Adding takes a row lock on the user (`SELECT … FOR NO KEY UPDATE`) before counting, so concurrent adds can't pass the limit, and it doesn't block foreign-key inserts for the same user. See [`004-watchlist/research.md`](004-watchlist/research.md) R1.

## 10. Observability

- **Request ID on every response and log line.** (Built)
- **Sentry on client and server**, with the trace carried on REST calls. CORS must allow the `sentry-trace` and `baggage` headers. (Decided)
- **No span per tick.** The client reports periodic summaries: tick-to-screen latency, reconnects, time spent stale, flush duration. (Decided)
- Latency compares device and server clocks, so it needs an offset estimate to be meaningful. (Proposed)
- Never log tokens, headers or query strings.

## 11. Failure behaviour (Decided)

| Failure | What the user sees |
|---|---|
| First load | Skeletons |
| REST error | Message with retry |
| Client socket drops | Reconnecting banner, last prices dimmed |
| Alpaca stream drops | Same, driven by the `status` message |
| Market closed | Last price with a "Market closed" badge |
| Favourite fails to save | The star reverts, with a message |
| Unknown symbol | Not-found screen |

## 12. Configuration

**Built:** `PORT`, `LOG_LEVEL`, `GUEST_RATE_PER_MINUTE`, `GUEST_RATE_BURST`, `TRUSTED_PROXIES`, `ALPACA_API_KEY`, `ALPACA_SECRET_KEY` (both required), `ALPACA_DATA_URL`, `ALPACA_TRADING_URL`, `ALPACA_STREAM_URL` (default `wss://stream.data.alpaca.markets/v2/iex`), `QUOTE_BACKFILL_INTERVAL` (default `2s`), `ALLOWED_ORIGINS` (comma-separated browser origins for `/v1/stream`; empty by default).
**Next:** database URL, token signing key.

Secrets live only in the backend's environment. Anything named `EXPO_PUBLIC_*` ships in the app and is public.

## 13. Open questions

- [ ] Final instrument list, and which crypto pairs to include for 24/7 activity
- [ ] Symbol limit on the free crypto stream. The docs don't state one; 2 to 4 pairs should be safe, but test it
- [ ] Token storage on web
- [ ] Hosting for the backend and Postgres; the backend needs an always-on process
- [ ] Screen designs

## 14. Next

1. Connect the Alpaca account
2. Set up Postgres, then finish guest authentication
