# Research: 001 Live quotes

Decisions behind [`plan.md`](./plan.md). Alpaca facts marked **checked** were confirmed on 2026-12-19 against the paper account: the snapshots call through the Alpaca MCP tools, and the stream with one short throwaway program (connect, authenticate, subscribe, unsubscribe, disconnect; keys never printed). Nothing in the test suite talks to Alpaca.

## R1. WebSocket library: `github.com/coder/websocket` v1.8.17

**Decision.** One library for both ends: the upstream client (`websocket.Dial`) and our `/v1/stream` server (`websocket.Accept`). Messages are read and written with `Conn.Read` / `Conn.Write` and `encoding/json`; the `wsjson` helper is not needed.

**Why it removes meaningful work (constitution VIII).** The standard library has no WebSocket. Writing RFC 6455 ourselves means the handshake, frame masking, fragmentation, control frames (ping, pong, close), close codes and UTF-8 checks: several hundred lines that are easy to get subtly wrong and would need their own tests. This library:
- has **no dependencies of its own** (its `go.mod` has no `require` block) and needs Go ≥ 1.26 (we use 1.27);
- takes a `context.Context` on every read, write, ping and dial, which matches how the rest of the service cancels work and lets Fx shutdown stop everything;
- is safe for one concurrent reader and one concurrent writer, which is the shape we need;
- checks the browser `Origin` itself (`AcceptOptions.OriginPatterns`, R11) and enforces a read limit (`SetReadLimit`, default 32 KiB).

**Checked in its source (v1.8.17):**
- `Accept` finds the `http.Hijacker` by following `Unwrap()`, so our logging middleware's `statusRecorder` (which has `Unwrap`) works unchanged.
- It does not clear connection deadlines itself, but `net/http` does on hijack (`conn.hijackLocked` calls `SetDeadline(time.Time{})`), so the server's 15 s `ReadTimeout` does not cut long-lived sockets.
- `http.Server.Shutdown` does not track hijacked connections, so our own shutdown must close client sockets (R12).

**Alternatives.** `gorilla/websocket` (no contexts; separate deadline management; one more dependency style to learn), `golang.org/x/net/websocket` (its own docs recommend other packages; no close-code handling), hand-written (rejected above).

## R2. Alpaca stream symbol limit: 30 *subscriptions*, so 15 symbols on two channels — **checked**

**Finding.** The free plan's "30 symbols" counts each symbol once **per channel**. Subscribing 16 symbols to both `trades` and `quotes` (32) got `{"T":"error","code":405,"msg":"symbol limit exceeded"}`; 15 on both (30) was accepted. After a 405 the subscription list is unchanged, as Alpaca's docs say.

*(Superseded 2026-12-20 by feature 006 research R2: prices subscribe to `trades` only, so 30 symbols stream; past that they are polled from the snapshots API, not refused.)*

**Decision.** `maxUpstreamSymbols = 15` (a constant: 30 ÷ 2 channels). The service refuses a subscription that would push the number of distinct upstream symbols past 15 with `symbol_limit` for those symbols, so 405 never happens in normal operation. If it does (for example, the limit changes), the symbols of the failed request get `symbol_limit` and their counts are rolled back (FR-008).

**Consequence for the app (owner decision, see plan *Spec alignment*).** The cap is shared by all users: at most 15 distinct stocks stream at once across everyone. The home list (up to 24 rows) and the watchlist (up to 24) cannot all stream. The app should subscribe only to rows on screen and expect `symbol_limit` for the rest (they still show their last REST price). Alternatives: trades only (30 symbols, no bid/ask and no quote price before the first trade) or quotes only (30 symbols, midpoint price, which §7.1 rejected for stocks).

## R3. Symbols Alpaca does not stream — **checked**

**Finding.** The IEX stream accepted, and listed in its `subscription` reply, an unknown symbol (`ZZZZQX`), a crypto pair (`BTCUSD`) and a badly formatted one (`A..B`). None caused an error. Alpaca's docs say error `400 invalid syntax` "can also be sent if the symbol in your subscription message is in invalid format", without naming the symbol.

**Decision.**
- Normally nothing is rejected: such symbols simply never get a price and become unavailable after 5 backfill runs (FR-018). The snapshots call leaves them out (**checked**: `BTCUSD` and `NOSUCHSYM` were absent from the response map).
- The rejection path stays, for safety: the stream client sends **one subscribe request at a time** and matches the reply to it. Symbols of that request missing from the next `subscription` list, or every symbol of the request when the reply is error 400, are reported as rejected and marked unavailable at once.

## R4. Upstream connection lifecycle

**Decision.** The consumer goroutine starts with the app but does not dial until the first symbol is wanted (FR-001). Then: dial → wait for `connected` → send auth → wait for `authenticated` (Alpaca allows 10 s; we give up after 10 s and reconnect) → subscribe the whole wanted set in one request. The connection stays open when the wanted set becomes empty (spec open question 1).

Reconnect after any read error, close or error code other than 402:
- delay = full jitter on an exponential cap: `rand(0, min(60 s, 1 s × 2^attempt))`; the attempt count resets after a connection authenticates;
- clients get `status: "reconnecting"` when the connection drops and `status: "live"` after the resubscribe is confirmed;
- 402 (auth failed): stop dialling, `status: "unavailable"`, log at error once (no key); recovers only on restart;
- 406 (connection limit): same backoff, `reconnecting`. Alpaca allows **one stream connection per account**: a second server, a laptop running `make run`, or an open Insomnia stream on the same keys causes 406 on whichever connects second;
- 407 (slow client) and 500: reconnect with backoff.

Subscription changes while disconnected only update the wanted set; the resubscribe after reconnecting sends the whole set.

## R5. Upstream read loop never waits on clients (FR-006, constitution VII)

**Decision.** The read loop decodes a frame (`[]json.RawMessage`, then each element by its `T`), maps trades and quotes to domain ticks, and calls `Service.Apply(tick)`. `Apply` takes the price-map mutex, applies FR-011/FR-013, and for each changed quote calls `Hub.Publish`, which only writes the quote into each subscribed client's *pending* map under that client's mutex. No socket write happens on this path. Client sockets are written by each client's own writer goroutine (R8).

## R6. Price rules (FR-011, FR-013)

Each symbol keeps `price`, `basis`, `source`, `asOf` (of the price), `bid`, `ask`, `quoteAsOf`.

| Update | Rule |
|---|---|
| Quote, `t < quoteAsOf` | dropped |
| Quote, otherwise | `bid`/`ask` updated (`0` → `null`). If `basis ≠ trade`, the midpoint exists (FR-011: one side 0 → the other; both 0 → none) and `t ≥ asOf`: price ← midpoint, `basis: quote` |
| Trade, `t < asOf` | dropped (whatever the current basis) |
| Trade, otherwise | price ← `p`, `basis: trade`, `asOf ← t` |

So a trade replaces a quote-based price at the same or a newer time, and a quote never replaces a trade-based price. A snapshot is applied as its `latestTrade` first, then its `latestQuote`, so the backfill's price is the last trade when Alpaca has one (FR-015), even when the quote is newer. A quote that changes only `bid`/`ask` still produces an update for clients.

This is the design input's rule ("drop updates older than the stored asOf"), stricter than the spec's per-basis wording in FR-013; see plan *Spec alignment*.

## R7. Backfill (FR-014 to FR-018)

**Decision.** A ticker every `QUOTE_BACKFILL_INTERVAL` (default 2 s) calls `Service.Backfill(ctx)`:
1. Pick symbols that have subscribers and either (a) no price and not unavailable, or (b) `previousClose` not fetched yet. None → return without a call.
2. One `GET {ALPACA_DATA_URL}/v2/stocks/snapshots?symbols=…&feed=iex` through `client.go`'s `get()` (at most 15 symbols, R2, so one call always fits).
3. Apply `latestTrade`, then `latestQuote`, with `source: api` (R6); set `previousClose` from `prevDailyBar.c` (or leave `null`), mark it fetched.
4. For each (a) symbol still without a price, `attempts++`; at 5, mark unavailable and publish one `unavailable` message listing every symbol marked in this run.
5. A failed call (non-2xx, timeout of 5 s) is logged at warn with the status only and does not count as an attempt.

A `subscribe` for an unavailable symbol, from any client, clears the mark and sets `attempts = 0`. A stream price for an unavailable symbol clears the mark (FR-018).

## R8. Client delivery: latest-only, 100 ms, never blocking (FR-023, constitution VII)

**Decision.** Each client has:
- `pending map[symbol]Quote`: `Publish` overwrites the entry, so only the latest quote per symbol survives;
- a small bounded queue (16) of control messages (`snapshot`, `status`, `unavailable`, `error`), in order;
- one writer goroutine: every 100 ms, it drains the control queue, then swaps out `pending` and sends it as one `quotes` batch if not empty. Each write has a 5 s timeout.

A slow client therefore misses intermediate prices and holds at most one quote per subscribed symbol. If its control queue is full or a write times out, the server closes it (code 1008, reason `slow_client`); other clients are never touched.

A `snapshot` is queued after each `subscribe`; a quote published between the subscribe and the snapshot is also in `pending`, so the app may see the same price twice but never an older one after a newer one.

## R9. Client authentication and token expiry (FR-028 to FR-030)

**Decision.**
- Feature 003's `auth.TokenIssuer` gains `VerifyWithExpiry(token) (userID string, expiresAt time.Time, err error)`, sharing the parsing code of `Verify`. `Verify` and REST behaviour are unchanged.
- `prices` declares the small interface it needs, `TokenVerifier`, bound in `app.go`: `func(t auth.TokenIssuer) prices.TokenVerifier { return t }` (conventions §5).
- On connect, a 5 s timer; the first message must be `auth`. Success → `ready`, and a timer to the token's `exp`. Each later valid `auth` resets that timer. At expiry: `error token_expired`, then close 1008.
- The server closes at the `exp` claim itself, not `exp` + the verifier's 30 s leeway: the app refreshes before expiry anyway (access tokens live 15 min).
- `unauthorized` (missing, late, invalid, expired, or any non-`auth` message before `ready`): error message, then close 1008. Re-auth as a different user ID than the socket's: treated as `unauthorized` (a socket belongs to one user; the plan records this as the answer to the spec's open edge case).

## R10. Fake time and fake sockets in tests (constitution IV)

**Finding.** `testing/synctest` advances fake time only when every goroutine in the bubble is durably blocked, and blocking on network I/O is **not** durable (`go doc testing/synctest`). A test that waits on a real socket and sleeps on fake time would hang.

**Decision.**
- **Time-dependent logic** runs against small interfaces faked with channels, inside `synctest.Test`: the client connection (`clientConn`: read, write, close) for auth timeout, expiry, 100 ms batching and slow clients; the stream connection for reconnect backoff; the repository (mockgen) for the backfill ticker.
- **Protocol behaviour that needs no waiting** runs against real sockets on `httptest.Server` with the library: the upgrade and origin check, subscribe → snapshot, mixed `T` arrays, auth handshake, 402/406, rejected symbols, refcount over two clients, disconnect → unsubscribe. They synchronise on messages, never on sleeps.
- The fake Alpaca stream goes in `sdk/alpaca/alpacatest/` (conventions §4): an `httptest.Server` speaking Alpaca's protocol, recording every action it receives and letting a test push frames or error codes.

## R11. Browser origins (`ALLOWED_ORIGINS`)

**Decision.** `ALLOWED_ORIGINS` is a comma-separated list of host patterns (e.g. `localhost:8081,*.example.com`) passed to `AcceptOptions.OriginPatterns`. Empty by default. The library already allows requests with **no** `Origin` header and requests whose `Origin` host equals the request host; anything else not matching is refused with 403 before the upgrade.

Effect on the React Native app: native WebSockets either send no `Origin` or one derived from the URL being opened, so they pass with no configuration. Only Expo web in a browser needs its dev origin listed.

## R12. Goroutines and shutdown (constitution VII)

**Decision.** `pkg/consumer` gets a tiny `Consumer` interface (`Run(ctx context.Context) error`) and `Runner`, which an Fx module invokes: on start it runs each consumer in a goroutine with a cancellable context; on stop it cancels and waits. `prices` runs three: the upstream stream, the backfill ticker and the stats logger.

Client sockets are owned by the hub: on stop it closes each with 1001 ("going away") and waits for every connection goroutine. Fx stops in reverse start order, and `RunServer` is invoked after the feature modules, so the HTTP server stops accepting first, then the hub closes sockets, then the consumers stop.

## R13. Logging (constitution VI)

**Decision.** No log line per tick, per batch or per client message. Logged:
- upstream: connected, authenticated, disconnected (with reason/code), reconnect scheduled (attempt, delay), 402 (error, once);
- subscription changes on the upstream at debug (symbols added/removed, total count), never with user IDs;
- clients: connected/closed at debug with the request ID and close reason;
- once a minute at info: trades, quotes and dropped stale ticks counted, backfill calls and symbols, unavailable symbols, connected clients, upstream symbols. Counters are fields of the service, reset each minute;
- never tokens, keys, raw Alpaca frames, query strings.

## R14. Rate budget

The backfill makes at most one snapshots call per interval: ≤ 30 calls a minute at 2 s, and 0 when every subscribed symbol has a price and a fetched previous close (SC-003). Alpaca's free plan allows 200 historical calls a minute per account, shared with the home list (cached, feature 002) and bars (cached 1 h, feature 005), so the stream leaves ≥ 170 a minute for the others. The stream itself has no request quota, only the symbol (R2) and connection (R4) limits.

## R15. Client message limits

**Decision.** `SetReadLimit(4096)` per client (an `auth` with a ~400-byte token, or 30 symbols of 15 characters, fits easily); a larger message closes the socket with 1009, as the library does. At most 30 symbols per `subscribe`/`unsubscribe` message, else `bad_request`. Symbols use `internal/symbol.Normalize` (format check and upper-case, no existence check); a bad one gets `invalid_symbol` with the symbol listed, and the rest of the message is still processed.
