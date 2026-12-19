---
description: "Task list for feature 001: live quotes"
---

# Tasks: 001 Live quotes

**Input**: [`plan.md`](./plan.md), [`spec.md`](./spec.md), [`dtos.md`](./dtos.md), [`research.md`](./research.md), [`data-model.md`](./data-model.md), [`contracts/stream.asyncapi.yaml`](./contracts/stream.asyncapi.yaml), [`quickstart.md`](./quickstart.md), `backend-service/.specify/memory/constitution.md`.

**Tests**: Requested, test first. Constitution IV: tests cover the token verifier, the runner, the sdk (snapshots, stream), price rules, subscriptions, backfill, consumers, the hub and the handler; no tests for plain types, DTOs, config or wiring. No test calls Alpaca.

**Order**: the phases follow the owner's build order (layer by layer). Story labels show which user story each task serves; every story is complete at the end of Phase 9.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel with other [P] tasks whose dependencies are done (different files, no dependency between them)
- **[US1]** live prices (P1), **[US2]** a price when the stream is quiet (P1), **[US3]** stale-price status (P2), **[US4]** symbols that never get a price (P2), **[US5]** signed-in clients for as long as the token is valid (P1), from spec.md

## Conventions

- Paths are relative to `backend-service/`. `prices/` means `services/trading/internal/prices/`; `alpaca/` means `sdk/alpaca/`.
- **Check gate**, from `backend-service/`, at the end of every implementation task. Fix the code until every step passes:
  1. `make generate`
  2. `gofmt -l .`, which must print nothing
  3. `make vet`
  4. `make build`
  5. `make test`
- **Test-first tasks** must fail for the expected reason before the matching implementation. Don't run the gate after them: Go won't compile a test that refers to missing code.
- **Fake time** (research R10): `testing/synctest` for every timer, ticker, deadline and backoff. Inside a bubble, never block on a real socket: time-dependent tests use channel-backed fake connections (`clientConn` in `prices/`, the stream's dialer seam in `alpaca/`). Real sockets (`httptest` + `coder/websocket`, `alpaca/alpacatest`) only for behaviour that doesn't wait on time; synchronise on messages, never on sleeps. Production code calls `time.Now()` and the `time` package; no injected clocks.
- **Mocks**: `alpaca/mocks/` (existing directives, regenerated); `prices/mocks/<file>_mock.go` via `//go:generate go tool mockgen -source=<file>.go -destination=mocks/<file>_mock.go -package=mocks`. Never hand-written.
- **Test names** describe behaviour, with an `// FR-xxx`, `// SC-xxx` or `// R<n>` (research) comment.
- **Logging** (research R13): never a line per tick, batch or client message; never tokens, keys, query strings or raw Alpaca frames.
- **Never edit** spec.md, dtos.md, plan.md, research.md, data-model.md or the contract during implementation; if one looks wrong, stop and ask.
- **Alpaca**: no task connects to the real Alpaca stream except T034, which needs the owner's go-ahead (one stream connection per account; research R4).
- **Same failure three times**: stop and report.
- **Explanations**: after each task, explain the change to the project owner on its own terms: why it was made, the idea behind it, and any effect on the React Native client (constitution workflow 5).
- **Spec alignment pending**: plan.md *Spec alignment* lists where the design differs from the spec (15-symbol cap instead of 30; one price-age rule instead of per-basis FR-013; what counts as a rejected symbol; additions). Tasks follow the plan.

---

## Phase 1: Setup

- [X] T001 Add the dependency and configuration (plan *New dependency*, *New configuration*; research R1, R11): `go get github.com/coder/websocket@v1.8.17` (`go.mod`, `go.sum`); in `services/trading/internal/config/config.go` add `AlpacaStreamURL` (`ALPACA_STREAM_URL`, default `wss://stream.data.alpaca.markets/v2/iex`), `QuoteBackfillInterval` (`QUOTE_BACKFILL_INTERVAL`, positive duration, default `2s`, joined into `Load`'s errors) and `AllowedOrigins` (`ALLOWED_ORIGINS`, comma-separated, trimmed, empty entries dropped, default none); add the three variables to `.env.example` with the defaults or blank, without reading `.env`. No test (config). Run the check gate.

---

## Phase 2: Foundational (blocking: verifier, runner, sdk)

**Purpose**: what every story needs: token expiry, owned goroutines, and Alpaca's stream and snapshots behind `sdk/alpaca`.

### Verifier with expiry (feature 003)

- [X] T002 [P] [US5] Tests first in `services/trading/internal/auth/token_test.go` (research R9): `VerifyWithExpiry` on an issued token returns the same user ID as `Verify` and `expiresAt` equal to the `expiresAt` from `Issue`; every token `Verify` rejects (wrong key id, bad signature, expired beyond leeway, non-UUID subject, garbage) is rejected by `VerifyWithExpiry` with `ErrInvalidToken`; existing `Verify` tests stay unchanged. Use `synctest` as the existing tests do. Confirm they fail.
- [X] T003 [US5] Implement `VerifyWithExpiry(token string) (userID string, expiresAt time.Time, err error)` on `auth.TokenIssuer` in `services/trading/internal/auth/token.go`, sharing one private parse function with `Verify` so REST behaviour is unchanged. T002 and every existing auth test pass. Run the check gate.

### Goroutine owner

- [X] T004 [P] Tests first in `pkg/consumer/runner_test.go` (research R12; constitution VII): with an `fx.Lifecycle` from `fxtest`, `Runner` starts each `Consumer` in its own goroutine on start; stop cancels their context and returns only after every `Run` has returned; a `Run` that returns a non-nil error (other than context cancellation) or panics is logged at error with the consumer's name and calls `fx.Shutdowner.Shutdown`. Confirm they fail.
- [X] T005 Implement `pkg/consumer/consumer.go` (`Consumer` interface: `Name() string`, `Run(ctx context.Context) error`) and `pkg/consumer/runner.go` (`Runner`, `NewRunner(lc fx.Lifecycle, sd fx.Shutdowner, log *zap.Logger)`, `Add(c Consumer)` usable from `fx.Invoke`). Nothing in `pkg/` imports `services/`. T004 passes. Run the check gate.

### sdk/alpaca: DTOs and snapshots

- [X] T006 Add Alpaca types to `alpaca/models.go` exactly as `dtos.md` §1–2: `Trade`, `Quote`, `Snapshot` (pointer parts), `SnapshotsResponse`, and the stream messages (`StreamAuth`, `StreamSubscribe` with `Trades`/`Quotes`, `StreamControl`, `StreamSubscription`, `StreamTrade`, `StreamQuote`); `Snapshot.PrevDailyBar` reuses the existing `Bar`. No test (plain types). Run the check gate.
- [X] T007 [P] [US2] Tests first in `alpaca/snapshots_test.go` (research R7; dtos.md §2): `Snapshots` sends `GET {DataURL}/v2/stocks/snapshots` with `symbols` comma-joined and `feed=iex` and the key headers; decodes the 2026-12-19 AAPL response from dtos.md §2 (nanosecond times, `ap: 0`, `prevDailyBar.c`); a symbol left out of the response is absent from the map; a part missing (`latestTrade` absent) is nil; 429 → `*APIError` with `RetryAfter`. Confirm they fail.
- [X] T008 [US2] Implement `alpaca/snapshots.go`: `Snapshots(ctx, symbols []string) (map[string]Snapshot, error)` through `client.go`'s `get()`; add it to the `Client` interface. T007 passes. Run the check gate.

### sdk/alpaca: stream

- [X] T009 Write the fake Alpaca stream `alpaca/alpacatest/stream.go` (research R10; go-conventions §4): an `httptest.Server` speaking Alpaca's protocol with `coder/websocket`: sends `connected`, accepts `auth` (configurable to answer `authenticated` or error 402/406), answers each subscribe/unsubscribe with the full `subscription` list (configurable to leave symbols out, or to answer error 400 or 405), records every action it received (with the key and secret replaced by `[set]`/`[empty]`, never their values), lets the test push frames (arrays with mixed `T`) and drop the connection, and counts connections. No test of its own (test helper). Run the check gate.
- [X] T010 [US1] Tests first in `alpaca/stream_test.go` against `alpacatest` (research R2–R5; dtos.md §1):
  - no connection before the first `Subscribe` (FR-001); the first connection sends `auth` with the configured key and secret, then, after `authenticated`, one subscribe with the same symbols on `trades` and `quotes`;
  - `Unsubscribe` sends both channels; a symbol subscribed again before its unsubscribe is answered is handled in order (one request in flight);
  - a frame `[t, q, t]` for two symbols calls `OnTrade`/`OnQuote` in order with decoded fields and nanosecond times;
  - a subscribe reply that leaves a symbol out, and error 400 to a subscribe, report the request's missing (resp. all) symbols as rejected-invalid; error 405 reports them as rejected-limit and the fake's list is unchanged;
  - 402 → `OnState(authFailed)` and no further connection; 406 and a dropped connection → `OnState(reconnecting)`, a new connection, re-auth, and one subscribe with the whole current set, then `OnState(connected)`;
  - backoff (under `synctest`, through an unexported dialer seam returning a channel-backed fake conn): delays grow from 1 s and never exceed 60 s; the attempt count resets after `authenticated`; `Run` returns when its context is cancelled.
  Confirm they fail.
- [X] T011 [US1] Implement `alpaca/stream.go` (plan *Upstream*): `Stream` interface (`Run(ctx, StreamHandler) error`, `Subscribe(symbols)`, `Unsubscribe(symbols)`, both non-blocking), `StreamHandler` (`OnTrade`, `OnQuote`, `OnState`, `OnRejected(symbols, reason)`), `StreamState` and rejection reason constants, `NewStream(Config, *zap.Logger) Stream` using `Config.StreamURL`; mockgen directive. Logs connects, auth, disconnects (code/reason) and scheduled reconnects (attempt, delay), never keys or frames. T010 passes. Run the check gate.

**Checkpoint**: tokens carry their expiry, consumers have an owner, and the sdk can stream and backfill.

---

## Phase 3: Price map (US1, US2)

- [X] T012 Write the prices types and seams: `prices/model.go` (data-model.md *Domain types*: `Basis`, `Source`, `Status`, `Trade`, `QuoteTick`, `Snapshot`, `Quote`, `Rejection`), `prices/dto.go` (client and server messages and `quoteDTO` per the contract, `bid`/`ask`/`previousClose` as nullable, `asOf`/`sentAt` in ms), and the interfaces the service depends on with mockgen directives: `Repository` in `prices/repository.go` (`Snapshots(ctx, symbols) (map[string]Snapshot, error)`, `Want(symbols)`, `Unwant(symbols)`) and `Hub` in `prices/hub.go` (`Publish(Quote)`, `Unavailable(symbols)`, `Status(Status)`, `SendError(clientID, code, symbols)`, `Track(clientID, symbols)`, `Untrack(clientID, symbols)`). No test (types and interfaces). Run the check gate.
- [X] T013 [P] [US1] Table tests first in `prices/service_test.go` for `Apply` (research R6; FR-011, FR-013; data-model.md `PriceState.price`, `PriceState.basis`, `PriceState.asOf`, `PriceState.bid`, `PriceState.ask`, `PriceState.quoteAsOf`), with a mocked `Hub` and `Repository` and one subscribed symbol:
  - first quote → midpoint, `basis: quote`; one side 0 → the other side, that side's `bid`/`ask` nil; both 0 → no price and nothing published;
  - trade after a quote-based price at the same or a newer time → `basis: trade`; trade older than the price's `asOf` → dropped (nothing published);
  - quote after a trade-based price → only `bid`/`ask` change and a quote is published with the trade price; quote older than `quoteAsOf` → dropped;
  - updates for symbols with no subscriber are ignored;
  - `source` follows the tick (`ws`/`api`).
  Confirm they fail.
- [X] T014 [US1] Implement `Service` with `Apply(Trade)` / `ApplyQuote(QuoteTick)` in `prices/service.go` (`NewService(repo Repository, hub Hub, log *zap.Logger) Service`, one mutex, `PriceState` per data-model.md, counters for trades, quotes and dropped ticks; mockgen directive). Publishing only calls `hub.Publish`; no I/O under the lock (research R5). T013 passes. Run the check gate.

---

## Phase 4: Upstream manager (US1, US3, US4)

- [X] T015 [P] [US1] Tests first in `prices/service_test.go` for subscriptions (FR-003, FR-004 as plan *Spec alignment*, FR-010, FR-022, FR-025; data-model.md `PriceState.refs` and *Upstream subscription set*):
  - two clients subscribe `AAPL` → `repo.Want([AAPL])` once; the first `Unsubscribe` → no `Unwant`; the second → `Unwant([AAPL])` and the state is gone;
  - `Subscribe` returns the snapshot (symbols with a price) and calls `hub.Track`; subscribing an already held symbol changes nothing but still returns it in the snapshot;
  - 15 distinct symbols held → a 16th from any client is refused (`symbol_limit` with that symbol) and not wanted; symbols already held by others are still accepted;
  - `Drop(client)` unsubscribes all its symbols;
  - `Reject(symbols, limit)` rolls back refs, unwants, and sends `symbol_limit` to the clients that held them; `Reject(symbols, invalid)` marks them unavailable and calls `hub.Unavailable` once ([US4]);
  - `SetStatus` calls `hub.Status` only on change ([US3]).
  Confirm they fail.
- [X] T016 [US1] Implement `Subscribe`, `Unsubscribe`, `Drop`, `Reject` and `SetStatus` in `prices/service.go` (`maxUpstreamSymbols = 15`, research R2). T015 and T013 pass. Run the check gate.
- [X] T017 [P] [US2] Tests first in `prices/repository_test.go` with a mocked `alpaca.Client` and `alpaca.Stream`: `Snapshots` maps `latestTrade` → `Trade`, `latestQuote` → `QuoteTick`, `prevDailyBar.c` → `PreviousClose`, all with `source: api`; missing parts → nil; a left-out symbol stays absent; an `*APIError` passes through; `Want`/`Unwant` call `Stream.Subscribe`/`Unsubscribe`. Confirm they fail.
- [X] T018 [US2] Implement `prices/repository.go` (`NewRepository(client alpaca.Client, stream alpaca.Stream) Repository`). T017 passes. Run the check gate.
- [X] T019 [P] [US1] Tests first in `prices/consumer_test.go` for the upstream consumer with mocked `Service` and `alpaca.Stream` (research R4, R5): `Run` calls `stream.Run` with itself; `OnTrade`/`OnQuote` call `Apply`/`ApplyQuote` with `source: ws` and the decoded fields; `OnState(connected)` → `SetStatus(live)`, `reconnecting` → `reconnecting`, `authFailed` → `unavailable` ([US3]); `OnRejected` → `Reject` with the matching reason ([US4]). Confirm they fail.
- [X] T020 [US1] Implement the upstream consumer in `prices/consumer.go` (`NewUpstreamConsumer(stream alpaca.Stream, svc Service) consumer.Consumer`). T019 passes. Run the check gate.

**Checkpoint**: Stories 1, 3 and 4's upstream side work: symbols are streamed on demand, counted, capped, and their status and rejections reach the service.

---

## Phase 5: Backfill (US2, US4)

- [X] T021 [P] [US2] Tests first (research R7; FR-014 to FR-018; SC-003, SC-005; data-model.md `PriceState.prevCloseFetched`, `PriceState.attempts`, `PriceState.unavailable`):
  - in `prices/service_test.go` for `Backfill(ctx)` with mocked `Repository` and `Hub`: every symbol priced and previous close fetched → no call; five missing → one `Snapshots` call with all five; a priced symbol whose previous close isn't fetched is included once, then never again; a snapshot's trade wins over its quote (trade applied first); `previousClose` appears in later published quotes; a symbol absent from 5 completed runs → unavailable, one `hub.Unavailable` listing every symbol marked in that run, and it is left out of later runs; a failed call doesn't count; `Subscribe` on an unavailable symbol resets it (attempts 0, polled again); a stream price clears unavailable;
  - in `prices/consumer_test.go` under `synctest`: the backfill consumer calls `Backfill` every `QUOTE_BACKFILL_INTERVAL` (2 s) and stops when its context is cancelled; each call has a 5 s timeout.
  Confirm they fail.
- [X] T022 [US2] Implement `Backfill` in `prices/service.go` (counters for calls and symbols) and the backfill consumer in `prices/consumer.go` (`NewBackfillConsumer(svc Service, interval time.Duration) consumer.Consumer`). Failed calls logged at warn with the status only. T021 passes. Run the check gate.

**Checkpoint**: Stories 2 and 4 work at the service level: missing prices and previous closes are filled in one call, and hopeless symbols are reported once.

---

## Phase 6: Client hub (US1)

- [X] T023 [P] [US1] Tests first in `prices/hub_test.go` under `synctest` with channel-backed fake connections (research R8; FR-023, FR-024; data-model.md `Client.pending`, `Client.control`, *Limits*):
  - ten `Publish` calls for one symbol within 100 ms → one `quotes` message with only the last; two symbols → one batch with both; nothing pending → nothing written;
  - `Publish` reaches only clients tracking the symbol; `Untrack` stops it;
  - control messages (`Unavailable`, `Status`, `SendError`, snapshot) are written in order, before that tick's quotes;
  - a client whose writes block: others still receive their batches on time; after the 5 s write timeout only that client is closed (1008 `slow_client`); a full control queue (16) closes only that client;
  - `sentAt` is the write time; quotes carry `asOf` in ms;
  - `CloseAll` closes every client with 1001 and returns after every writer goroutine has exited.
  Confirm they fail.
- [X] T024 [US1] Implement `prices/hub.go` (`NewHub(log *zap.Logger) Hub`; `Register(conn clientConn, requestID string) *client`, `Remove`, `CloseAll`; the `clientConn` interface: `Write(ctx, []byte) error`, `Read(ctx) ([]byte, error)`, `Close(code, reason) error`). Writer goroutines recover panics (plan exception 2). No log per batch. T023 passes. Run the check gate.

---

## Phase 7: Client socket handler (US5, US1, US4)

- [X] T025 [P] [US5] Tests first in `prices/handler_test.go` under `synctest`, driving the handler's connection loop with a fake `clientConn`, a mocked `TokenVerifier` and a mocked `Service` (research R9; FR-028 to FR-030; SC-006; data-model.md `Client.userID`, `Client.expiresAt`, `Client.state`):
  - no message within 5 s → `error unauthorized`, close 1008; a bad token → same; a `subscribe` before `auth` → same, and the service is never called;
  - a valid `auth` → `ready`; when the upstream is not live, `status` follows `ready`;
  - token expiring at T → at T `error token_expired` and close 1008; a valid re-auth before T with a later expiry → still open after T, closed at the new expiry, subscriptions unchanged;
  - re-auth with a token for another user → `unauthorized`, close; an invalid re-auth → same;
  - closing for any reason calls `service.Drop` exactly once.
  Confirm they fail.
- [X] T026 [P] [US1] Add to `prices/handler_test.go` (FR-020 to FR-026; research R11, R15):
  - under `synctest` with fake conns: `subscribe` → the service gets the normalised symbols and a `snapshot` is sent; refused symbols → `error symbol_limit` with them; `a b` → `error invalid_symbol` with `["a b"]` while the valid symbols in the same message are subscribed; 31 symbols → `bad_request`; unknown `type`, malformed JSON → `bad_request`, socket open; `unsubscribe` → service called, no reply;
  - over a real socket (`httptest.Server` with `NewRoutes`, client `websocket.Dial`): the upgrade works through the shared middleware chain; an `Origin` not matching `ALLOWED_ORIGINS` and not the host → HTTP 403 and no upgrade; no `Origin` → accepted; a 5,000-byte message → close 1009 ([US5]); disconnecting calls `service.Drop`.
  Confirm they fail.
- [X] T027 [US5] Implement `prices/handler.go` (`Handler` with `Stream(w, r)`, `NewHandler(svc Service, hub Hub, v TokenVerifier, cfg HandlerConfig, log *zap.Logger) Handler`; `TokenVerifier` interface `VerifyWithExpiry`; `websocket.Accept` with `OriginPatterns`, compression off, `SetReadLimit(4096)`; the connection loop on `clientConn`; symbols through `internal/symbol.Normalize`) and `prices/routes.go` (`NewRoutes(h Handler) []httpx.Route` → `GET /v1/stream`, no `RequireAuth`: plan exception 1). Logs connect and close at debug with the request ID and close reason, never the token. T025 and T026 pass. Run the check gate.

**Checkpoint**: Stories 1 and 5 work end to end against fakes: sign in, subscribe, receive batches, re-auth, expiry.

---

## Phase 8: Wiring (all stories)

- [X] T028 [P] Tests first in `prices/consumer_test.go` for the stats consumer under `synctest` with `zaptest/observer` (research R13; constitution VI): one info line every 60 s with trades, quotes, dropped, backfill calls, backfill symbols, unavailable, clients and upstream symbols; counters reset after each line; no other log line is produced by ticks. Confirm they fail.
- [X] T029 Implement the stats consumer in `prices/consumer.go` (`NewStatsConsumer(svc Service, hub Hub, log *zap.Logger) consumer.Consumer`; `Service.TakeStats()` and `Hub.Count()`). T028 passes. Run the check gate.
- [X] T030 Write `prices/module.go` (`fx.Module("prices", …)` providing `NewRepository`, `NewService`, `NewHub`, `NewHandler` (config from `config.Config`), routes into `group:"routes,flatten"`; `fx.Invoke` adding the upstream, backfill and stats consumers to a `consumer.Runner`, and an `OnStop` hook calling `hub.CloseAll`); in `services/trading/internal/app/app.go` provide `alpaca.NewStream` from config, bind `func(t auth.TokenIssuer) prices.TokenVerifier { return t }`, and add `prices.Module` after `bars.Module` (before `httpx.RunServer`, so the server stops first; research R12). No test (wiring). Run the check gate, then start `make run PORT=<free port>` and confirm: no fx errors; no upstream connection logged in the first 10 s (FR-001, SC-001); `GET /v1/stream` without an upgrade answers an HTTP error, not a 404; Ctrl-C (SIGINT to the process you started) exits within 5 s with no error lines. Do not connect a client (that would open the real Alpaca stream; see T034). Stop only the process you started.

---

## Phase 9: Polish and cross-cutting

- [ ] T031 [P] Check `contracts/stream.asyncapi.yaml` against `prices/dto.go` and `prices/handler.go`: every message type, field name, nullability, enum value, error code, close code (1008 with reason, 1001, 1009), the 30-symbol and 4096-byte limits, and the `status`-after-`ready` rule. If they differ, stop and ask; don't edit the contract.
- [X] T032 [P] Update `../specs/00-architecture.md` (plan *Order of work* step 13; constitution workflow 3): §7.1 — replace the fixed list with on-demand, reference-counted trades and quotes subscriptions; the 15-symbol cap (Alpaca counts each channel; research R2); last trade with quote-midpoint fallback; the 2 s snapshots backfill with previous close; unavailable after 5 runs; one stream connection per account (406). §7.2 — Proposed → Built with a link to this contract; the full message table including `unavailable`; the Quote type with `basis`, `source`, `bid`, `ask`; error codes including `token_expired`; re-auth on the same socket; close codes. §12 — `ALPACA_STREAM_URL`, `QUOTE_BACKFILL_INTERVAL`, `ALLOWED_ORIGINS` Built.
- [X] T033 Final gate: `make generate`, `gofmt -l .` (prints nothing), `make vet`, `make build`, `make test`, `make test-db`. Confirm: Alpaca types are imported only in `sdk/alpaca`, `prices/repository.go`, `prices/consumer.go`, the other features' repositories, `app.go` and tests (`grep -rn 'sdk/alpaca' services/`); `pkg/consumer` imports nothing from `services/`; no package-level mutable state; mocks only generated; no `log`/`zap` call on the per-tick paths (`Apply`, `ApplyQuote`, `Publish`, `OnTrade`, `OnQuote`).
- [ ] T034 Ask the owner before this task: it opens the real Alpaca stream with the account's keys, and nothing else may be connected to it. With approval, run the manual scenarios in `quickstart.md` §3 against a server on a free port and report the results. Stop the server afterwards (only the process you started).

---

## Dependencies & execution order

- **Phase 1** → everything.
- **Phase 2**: T002→T003, T004→T005, T006→T007→T008, T006→T009→T010→T011. The three groups are independent.
- **Phase 3** needs T006 (types used by mocks) and T012; T013→T014.
- **Phase 4** needs Phase 3; T015→T016; T017→T018 (needs T008, T011); T019→T020 (needs T011, T016).
- **Phase 5** needs T016 and T018: T021→T022.
- **Phase 6** needs T012 only: T023→T024 (can run beside Phases 4–5).
- **Phase 7** needs T003, T016 and T024: T025, T026 → T027.
- **Phase 8** needs every earlier phase: T028→T029→T030.
- **Phase 9** needs T030: T031 and T032 in parallel, then T033, then T034.

### Story completion

| Story | Complete after | Independent test |
|---|---|---|
| US1 live prices | T030 | Fake stream pushes a trade for a subscribed symbol → the client gets one `quotes` batch with `basis: trade`, `source: ws` (T010, T013, T023, T026) |
| US2 price when quiet | T030 | Mocked snapshots with no stream ticks → a quote with `source: api` and `previousClose` within one 2 s tick (T021) |
| US3 stale status | T030 | Fake stream drops → `status reconnecting`, then `live` after resubscribe (T010, T015, T019) |
| US4 never priced | T030 | A symbol absent from 5 backfill runs → one `unavailable` message, no further calls (T021) |
| US5 signed-in only | T030 | No auth in 5 s → closed; expiry → `token_expired`; re-auth extends (T025) |

### Parallel examples

```text
# Phase 2, three independent groups:
T002 (auth tests)      T004 (runner tests)      T006 → T007 (snapshots tests)
# After T012:
T013 (price rules tests)   T023 (hub tests)
# Phase 4 test files:
T015 (service tests)   T017 (repository tests)   T019 (consumer tests)
# Phase 9:
T031 (contract check)   T032 (architecture doc)
```

## Implementation strategy

- **MVP**: Phases 1–7 give US1, US2 and US5 against fakes: prices on demand, backfill and signed-in sockets. US3 and US4 come with them (their logic is in Phases 4–5) and are wired in Phase 8.
- Each phase ends with the check gate passing, so the tree always builds and tests pass.
- The real Alpaca stream is touched only in T034, with the owner's approval.
