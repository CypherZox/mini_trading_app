# Implementation plan: 001 Live quotes

**Branch**: `001-live-quotes` | **Date**: 2026-12-19 | **Spec**: [`spec.md`](./spec.md)

**Inputs**: [`spec.md`](./spec.md) (with its 2026-12-19 clarifications), [`dtos.md`](./dtos.md), `backend-service/.specify/memory/constitution.md` (especially VI and VII), [`../00-architecture.md`](../00-architecture.md) §7, [`../go-conventions.md`](../go-conventions.md), and the patterns of features 002–005 (`sdk/alpaca` client and `get()`, `internal/symbol`, `bars` caches and in-flight sharing, `watchlist` routes, `auth` tokens).

## Summary

Signed-in clients open `GET /v1/stream`, authenticate with their access token as the first message, and subscribe to US stock symbols. The backend keeps one Alpaca IEX stream connection, opened on the first subscription, and subscribes each symbol's trades and quotes while at least one client wants it (reference-counted, at most 15 symbols because Alpaca counts each channel; research R2). The price is the last trade; before the first trade it is the quote midpoint. A 2-second backfill fills symbols without a price, and every symbol's previous close, with one batched snapshots call; symbols that still have no price after 5 runs are reported unavailable. Each client receives at most one `quotes` batch per 100 ms holding only the latest quote per symbol, so the upstream read loop never waits on a client and slow clients never build a backlog.

## Technical context

| Item | Value |
|---|---|
| Language | Go 1.27.5, module `github.com/CypherZox/sarwa_mini_trading/backend-service` |
| WebSocket | `github.com/coder/websocket` v1.8.17, both ends (research R1) |
| HTTP | `net/http` `ServeMux`; `GET /v1/stream` upgraded by `websocket.Accept` |
| Upstream | Alpaca IEX stream (`ALPACA_STREAM_URL`), snapshots on the data host (`ALPACA_DATA_URL`), via `sdk/alpaca` only |
| Storage | None. Price map, subscriptions and clients in memory |
| Auth | Feature 003's token issuer, extended with `VerifyWithExpiry` (research R9) |
| Time | `time.Now()` and `time` timers in production; `testing/synctest` in tests, with channel-based fake connections (research R10) |
| DI | Uber Fx; `prices.Module`; goroutines owned by `pkg/consumer.Runner` and the hub (research R12) |
| Tests | Unit tests (`make test`); fake Alpaca stream in `sdk/alpaca/alpacatest`; mocks via `go tool mockgen` |
| Performance | One upstream connection; ≤ 1 snapshots call per 2 s; per client ≤ 10 `quotes` batches a second |
| Limits | 15 upstream symbols, 30 symbols per client message, 4096-byte client messages (data-model *Limits*) |
| Rate budget | ≤ 30 market data calls a minute, 0 when nothing is missing (research R14) |

### New dependency (constitution VIII)

`github.com/coder/websocket` v1.8.17. The standard library has no WebSocket; this library has no dependencies of its own, uses `context.Context` throughout, checks `Origin` and limits message size. Alternatives and the source checks are in research R1. No other new dependencies.

### New configuration

| Variable | Default | Notes |
|---|---|---|
| `ALPACA_STREAM_URL` | `wss://stream.data.alpaca.markets/v2/iex` | Tests point it at `alpacatest` |
| `QUOTE_BACKFILL_INTERVAL` | `2s` | Positive duration |
| `ALLOWED_ORIGINS` | empty | Comma-separated host patterns for browsers (research R11) |

Added to `config.Config`, `.env.example` (blank or default values, never copied from `.env`) and `00-architecture.md` §12.

## Constitution check

| Principle | Result |
|---|---|
| I. Layered design | Handler: upgrade, auth handshake, decode client messages, call the service. Consumer (`consumer.go`): maps Alpaca stream events to service calls. Service: price rules, reference counts, cap, backfill, unavailable, status. Repository: snapshots call and feed control, mapping Alpaca types to domain types. The hub delivers messages to sockets and holds no rules. |
| II. Interfaces and DI | `Handler`, `Service`, `Repository`, `Hub`, `TokenVerifier` interfaces with private structs and `NewX`; one `prices.Module`; all state in struct fields; mocks generated. |
| III. Explicit boundaries | Alpaca frames, `T` codes, error codes and URLs stay in `sdk/alpaca`, mapped in `prices/repository.go` and `prices/consumer.go` (allowed). `pkg/consumer` imports nothing from `services/`. |
| IV. Focused testing | Tests for the stream client, snapshots, price rules, subscriptions, backfill, hub batching, handler handshake and messages, and the runner. None for `module.go`, routes or config wiring. Fake time via `synctest`; no live Alpaca. |
| V. Security | The token is required as the first message within 5 s and re-checked at expiry (see exception 1). Keys only in sdk messages and headers; never logged or sent. No user data read or written. |
| VI. Traceability | The upgrade request passes the shared request ID, logging and recovery middleware; socket logs carry the request ID. No log line or span per tick; one stats line a minute (research R13). Client errors use codes, never internal details. |
| VII. Resilient live data | Read loop never waits on clients (R5); latest-only pending map per client (R8); older ticks dropped (R6); backoff with full jitter and resubscribe (R4); `status` and `unavailable` tell clients about stale data (R4, R7); every goroutine owned and stopped at shutdown (R12). |
| VIII. Simplicity | One dependency, justified. No crypto stream, no idle disconnect, no stale refresh: the places for them are the spec's open questions. |
| Workflow 3 | Contract change: tasks update `00-architecture.md` §7.1, §7.2 and §12 in the same change. |

**Exceptions**

1. **`/v1/stream` is not behind `middleware.RequireAuth`** (V, VI "route-specific concerns composed with `middleware.Chain`"). Browsers cannot set an `Authorization` header on a WebSocket, so the token is the first message (§7.2), checked by the handler with the same verifier. Rejected simpler options: the token in the URL query (logged by proxies and our own access logs) or smuggled in `Sec-WebSocket-Protocol` (non-standard; the server must echo it back).
2. **Goroutines outside the request's panic recovery** (VI). Each client's writer goroutine and each consumer recover a panic, log it with the request ID or consumer name, and close that client or stop the app through `fx.Shutdowner`. Rejected: no recovery (a panic in one client's writer would kill every connection).

## Spec alignment (owner decision needed)

The plan follows the design input and live checks where they differ from the spec. Amend the spec before `/speckit-tasks`, or tell me to change the plan:

| Spec | Says | Plan does | Why |
|---|---|---|---|
| FR-004, Story 4 | at most 30 distinct upstream symbols | **15**, shared by all users | Checked: Alpaca counts each symbol once per channel; 16 symbols on trades and quotes got 405 (research R2). The app should subscribe only to rows on screen. Alternatives: trades only or quotes only (30 symbols each) |
| FR-013 | drop an update older than the stored time "for the same basis" | drop a trade older than the price's `asOf`; a trade replaces a quote-based price at the same or newer time; a quote never replaces a trade-based price; quotes still update bid/ask against their own time | Design input; one rule for the price, as constitution VII states it (research R6) |
| FR-008, FR-018 "Alpaca rejects a symbol" | rejection names symbols | Alpaca accepted `ZZZZQX`, `BTCUSD` and `A..B`; only error 400 for a whole request, or a symbol left out of the reply, counts as a rejection (all the request's symbols) | Checked (research R3) |
| — (additions) | not in the spec | `status` sent right after `ready` when the upstream is not live; ≤ 30 symbols and ≤ 4096 bytes per client message; re-auth as another user → `unauthorized`; close codes (1008, 1001, 1009); slow clients closed | Design input and research R8, R9, R15 |

## Project structure

### Documentation (`specs/001-live-quotes/`)

```text
spec.md  dtos.md  plan.md  research.md  data-model.md  quickstart.md
contracts/stream.asyncapi.yaml
tasks.md            (next: /speckit-tasks)
```

### Source (`backend-service/`)

```text
go.mod / go.sum             EDIT  require github.com/coder/websocket v1.8.17

sdk/alpaca/
├── client.go               EDIT  Config.StreamURL; Client gains Snapshots
├── snapshots.go            NEW   GET {Data}/v2/stocks/snapshots?symbols&feed=iex via get(); left-out symbols absent
├── stream.go               (stub) Stream: Run(ctx, StreamHandler), Subscribe, Unsubscribe; dial, auth, one request
│                                 in flight, frame routing by T, rejection matching, backoff, 402/405/406
├── models.go               EDIT  Trade, Quote, Snapshot; stream messages (dtos.md §1–2)
├── alpacatest/stream.go    NEW   fake Alpaca stream on httptest + coder/websocket; records actions, pushes frames/errors
├── *_test.go               NEW   snapshots_test.go, stream_test.go
└── mocks/                  REGEN (Client, Stream)

pkg/consumer/
├── consumer.go             (stub) Consumer interface: Run(ctx) error
├── runner.go               (stub) Runner: Fx OnStart runs each consumer in an owned goroutine; OnStop cancels and waits;
│                                 a panic or unexpected error is logged and shuts the app down
└── runner_test.go          NEW

services/trading/internal/
├── auth/token.go           EDIT  VerifyWithExpiry (shares Verify's parsing); token_test.go cases
├── config/config.go        EDIT  AlpacaStreamURL, QuoteBackfillInterval, AllowedOrigins
├── app/app.go              EDIT  stream client provider; TokenVerifier binding; prices.Module after bars.Module
└── prices/
    ├── model.go            (stub) data-model *Domain types*
    ├── dto.go              NEW   client and server messages, quoteDTO (contract)
    ├── repository.go       (stub) Repository: Snapshots(ctx, symbols) → map[string]Snapshot; Want/Unwant(symbols)
    ├── consumer.go         (stub) upstream consumer (StreamHandler → Service), backfill ticker, stats logger
    ├── service.go          (stub) price map (R6), refs and cap, Subscribe/Unsubscribe/Drop, Apply, Backfill,
    │                             Reject, SetStatus, stats counters
    ├── hub.go              (stub) clients, symbol→clients index, pending maps, control queues, writer goroutines,
    │                             Publish/Unavailable/Status, CloseAll on stop
    ├── handler.go          (stub) Accept (origin patterns, read limit), auth handshake and expiry timer,
    │                             message loop
    ├── routes.go           (stub) GET /v1/stream (no RequireAuth; exception 1)
    ├── module.go           (stub) fx.Module("prices", …), consumers into consumer.Runner, hub OnStop
    ├── *_test.go           (stubs) service_test.go NEW, consumer_test.go, hub_test.go, handler_test.go
    └── mocks/              GEN

.env.example                EDIT  ALPACA_STREAM_URL, QUOTE_BACKFILL_INTERVAL, ALLOWED_ORIGINS
```

## Design

### Upstream (`sdk/alpaca/stream.go`)

`Stream.Run(ctx, h)` waits until the wanted set is non-empty (FR-001), then loops: dial → `connected` → auth → `authenticated` (10 s) → subscribe the whole wanted set → read frames. `Subscribe`/`Unsubscribe` only change the wanted set and wake the loop; changes go out as one request at a time, each matched to its `subscription` or `error` reply (research R3). Frames decode as `[]json.RawMessage`; each element is routed by `T`: `t` → `h.OnTrade`, `q` → `h.OnQuote`, `subscription` → match, `error` → by code, `success` → handshake. Error codes and backoff as research R4; states reported through `h.OnState(connected | reconnecting | authFailed)`. Handler callbacks must not block (they are the service's mutex-guarded updates).

### Snapshots (`sdk/alpaca/snapshots.go`)

`Snapshots(ctx, symbols)` → `map[string]Snapshot` through `get(ctx, DataURL, "/v2/stocks/snapshots", {symbols, feed=iex})`. The response's top-level map is returned as is; left-out symbols are simply absent (dtos.md §2).

### Service (`prices/service.go`)

One mutex guards the price map, refs, the wanted set and the counters. Operations:
- `Subscribe(client, symbols)` → per symbol: already held → nothing; cap reached → `symbol_limit`; 0→1 → new `PriceState`, `repo.Want`; unavailable → reset (FR-018). Returns the snapshot (symbols with a price) and the refused symbols; registers the client's symbols with the hub.
- `Unsubscribe(client, symbols)` and `Drop(client)` (disconnect, FR-025) → refs down; 1→0 → delete state, `repo.Unwant`.
- `Apply(trade | quote)` → research R6; on change, `hub.Publish(quote)`. Counts trades, quotes and dropped ticks.
- `Backfill(ctx)` → research R7.
- `Reject(symbols, reason)` → `symbol_limit` to the requesting clients with rollback, or unavailable.
- `SetStatus(status)` → `hub.Status` on change.

### Hub (`prices/hub.go`)

Holds clients and a symbol → clients index. `Publish` writes into each subscribed client's pending map; `Unavailable`, `Status` and per-client messages go into control queues; nothing writes a socket except each client's writer goroutine (research R8). The hub owns every client goroutine and closes all sockets on Fx stop (research R12).

### Handler (`prices/handler.go`)

`websocket.Accept` with `OriginPatterns` from `ALLOWED_ORIGINS`, compression off, `SetReadLimit(4096)`. The handler goroutine (the HTTP request's) runs the read loop: 5 s auth deadline, then `subscribe`/`unsubscribe`/`auth` dispatch, `bad_request` for anything else. The expiry timer is reset by each valid `auth` (research R9). It works on a `clientConn` interface (read, write, close) so tests drive it with a channel-backed fake (research R10).

### Consumers (`prices/consumer.go`)

- `upstreamConsumer.Run(ctx)` → `stream.Run(ctx, c)`; `OnTrade`/`OnQuote` map to domain ticks (`source: ws`) and call `service.Apply`; `OnState` → `service.SetStatus`; rejections → `service.Reject`.
- `backfillConsumer.Run(ctx)` → `time.NewTicker(interval)`; each tick `service.Backfill(ctx)`.
- `statsConsumer.Run(ctx)` → every 60 s, read and reset the service's counters and log one line.

## Tests

| Area | File | Covers |
|---|---|---|
| Snapshots | `sdk/alpaca/snapshots_test.go` | path, `symbols`, `feed=iex`, keys; decoding of the 2026-12-19 response; left-out symbols; 429 → `RetryAfter` |
| Stream | `sdk/alpaca/stream_test.go` (fake stream) | no dial before the first wanted symbol; auth message then subscribe with trades and quotes; one request in flight; mixed `t`/`q`/`subscription` arrays; a symbol left out of the reply and error 400 → rejected; 405 → limit rejection; 402 → `authFailed`, no redial; 406 → reconnecting, redial (backoff delays under `synctest` with a fake dialer); resubscribe of the whole set after a reconnect |
| Runner | `pkg/consumer/runner_test.go` | start runs, stop cancels and waits, error/panic shuts down |
| Token | `auth/token_test.go` | `VerifyWithExpiry` returns `exp`; same rejections as `Verify` |
| Price rules | `prices/service_test.go` (table) | trade vs quote precedence; stale trade, stale quote; quote at equal time; midpoint rules (both sides, one side 0, both 0); bid/ask-only update; snapshot order (trade then quote) |
| Subscriptions | `prices/service_test.go` (mocked repository and hub) | refcount over two clients; Want only on 0→1, Unwant on 1→0; cap of 15 → `symbol_limit`; disconnect drops all; limit rejection rolls back |
| Backfill | `prices/service_test.go`, `consumer_test.go` (`synctest`) | no call when complete; one batched call; `previousClose` once; failed call not counted; unavailable after 5 with one message; resubscribe resets; stream price clears unavailable; ticker period |
| Hub | `prices/hub_test.go` (`synctest`, fake conns) | 100 ms batches with only the latest per symbol; a blocked client doesn't delay others; full control queue or write timeout closes only that client; `Publish` reaches only subscribers; CloseAll |
| Handler | `prices/handler_test.go` (`synctest` with fake conns; `httptest` for the upgrade) | auth timeout; bad token; message before auth; re-auth extends; re-auth as another user; expiry → `token_expired` and close; subscribe → snapshot; `invalid_symbol`, `bad_request`, > 30 symbols; origin refused (403); oversized message closes; disconnect unsubscribes |

## Order of work

1. Dependency and configuration: `go get github.com/coder/websocket@v1.8.17`; three config variables; `.env.example`.
2. `auth.VerifyWithExpiry`, tests first.
3. `pkg/consumer` runner, tests first.
4. `sdk/alpaca` snapshots, tests first.
5. `sdk/alpaca/alpacatest` fake stream, then `stream.go`, tests first.
6. `prices` model and price rules (`Apply`), table tests first.
7. Subscriptions, cap and rejections, tests first.
8. Backfill and its consumer, tests first.
9. Hub, tests first.
10. Handler and routes, tests first.
11. Upstream and stats consumers; `module.go`; `app.go`. `make run` starts; no upstream connection until a subscription.
12. Check the contract against the code (messages, fields, codes, close codes).
13. Update `00-architecture.md` §7.1 (on-demand reference-counted subscriptions, 15-symbol cap, trades with quote fallback, snapshots backfill and previous close, unavailable symbols, one connection per account and 406), §7.2 (Proposed → Built; every message including `unavailable`, `basis`, `source`, `bid`, `ask`, `previousClose`, `token_expired`, re-auth, close codes; link to this contract) and §12 (the three variables).
14. Final gate: `make generate`, `gofmt -l .` (prints nothing), `make vet`, `make build`, `make test`, `make test-db`.
15. Quickstart §3 against a running server, one stream connection at a time.

## Complexity tracking

| Item | Why needed | Simpler alternative rejected because |
|---|---|---|
| New dependency `coder/websocket` | No WebSocket in the standard library | Hand-written RFC 6455 is several hundred error-prone lines (research R1) |
| Exception 1 (in-band auth) | Browsers can't send `Authorization` on a WebSocket | Token in the URL leaks into logs |
| Exception 2 (recovery in owned goroutines) | Request middleware can't cover goroutines | One client's panic would kill the process |
