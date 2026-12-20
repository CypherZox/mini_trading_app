# Implementation plan: 006 Live candles and subscription capacity

**Branch**: `006-live-bars` | **Date**: 2026-12-19 | **Spec**: [`spec.md`](./spec.md) (second version)

**Inputs**:
- [`spec.md`](./spec.md);
- `backend-service/.specify/memory/constitution.md`, especially VI and VII;
- [`../00-architecture.md`](../00-architecture.md) §6 and §7;
- feature 001 ([plan](../001-live-quotes/plan.md), [research](../001-live-quotes/research.md)) and feature 005 ([plan](../005-price-history/plan.md)), which this extends. Price-only clients keep their behaviour, except that capacity is counted in subscriptions.

## Summary

Capacity moves from "15 symbols" to **30 upstream subscriptions**, counted per (symbol, channel group) across all clients *(amended 2026-12-20, owner decision; see the amendment at the end)*:
- prices = trades, cost 1;
- quotes = quotes, cost 1 (live bid and ask; opt-in, for the detail screen);
- bars = bars + updatedBars + dailyBars, cost 3.

Cost is charged when a group's first client arrives and released after its last leaves. A subscribe is admitted symbol by symbol, in message order. Quotes and candles that don't fit get `symbol_limit` with their channel, so Alpaca never has to refuse. Prices that don't fit are never refused: the symbol is polled from the snapshots API on every backfill run and moves to the stream, first come first served, when room frees. With prices only, 30 symbols stream.

On top of that, a client can add `"channels":["bars"]`:
- **Upstream:** the Alpaca stream client subscribes a second channel group.
- **Delivery:** candles arrive as a new `bars` message in the existing 100 ms batch, with the latest version per (symbol, kind, time); distinct minutes are never merged.
- **Unavailable symbols:** a candle-only symbol is checked through the existing snapshots backfill.

Feature 005's history accepts `1Min` in explicit windows, so the app can rebuild the current candle; the merge rules are in quickstart §2.

## Technical context

| Item | Value |
|---|---|
| Language | Go 1.27.5, module `github.com/CypherZox/sarwa_mini_trading/backend-service` |
| Dependencies | None new; `coder/websocket` v1.8.17 from feature 001 |
| Upstream | The same single Alpaca IEX stream connection; new keys `bars`, `updatedBars`, `dailyBars`; elements `b`, `u`, `d` (research R1) |
| Storage | None; all in memory |
| Time | New York location loaded once in `prices` (research R3); `synctest` in tests |
| Tests | `make test` (always `-race`); fake stream `sdk/alpaca/alpacatest`; mocks via `go tool mockgen`; a seeded random-walk capacity test (research R11) |
| Performance | Candles ride the 100 ms batch; the read loop never waits (research R7) |
| Limits | 30 upstream subscriptions; 120 waiting minutes per symbol per client; 2,000 one-minute history bars (data-model *Limits*) |
| Rate budget | Snapshots: still at most one call per 2 s, only while something is missing or unconfirmed. History: one `1Min` call per chart open, cached |
| Configuration | None new |

All unknowns are resolved in research. Two facts are **to check** in one approved live run (quickstart §4): the candle channels' cost (one constant) and the daily `t`, which is normalised either way.

## Constitution check

*Pre-design and post-design: pass. Feature 001's two exceptions still apply unchanged; there are no new ones.*

| Principle | Result |
|---|---|
| I. Layered design | **Handler:** decodes and validates `channels`, then calls the service. **Consumer:** maps `alpaca.Bar` to `prices.Bar`. **Service:** capacity, reference counts, unavailable and daily-order rules. **Repository:** `WantBars`/`UnwantBars`. **Hub:** delivery only. **005:** the model and the query only. |
| II. Interfaces and DI | `Stream`, `Service`, `Hub` and `Repository` gain methods; `BarHandler` is new. No package-level state: the location lives in a struct field. Mocks regenerated, never edited. |
| III. Explicit boundaries | Channel keys, `T` codes and `StreamBar` stay in `sdk/alpaca`, mapped in `prices/consumer.go` and `prices/repository.go`. Clients see `"prices"` and `"bars"`, never Alpaca names. |
| IV. Focused testing | Tests for capacity, stream groups and decoding, unavailable for candle-only symbols, hub batching and bounds, handler `channels`, and `1Min`. None for wiring. Fake time; no Alpaca. |
| V. Security | No new route. `/v1/stream` keeps in-band auth (001 exception 1); history keeps `RequireAuth`. No keys in candles or logs. |
| VI. Traceability | No log per candle; counters go into the minute stats line (research R10). Errors use codes. |
| VII. Resilient live data | The read loop only touches memory. The candle backlog is bounded and slow clients are closed by the existing rules (R7). Stale daily candles are dropped. Minute versions are latest-wins: they are versions of a fixed interval, not ticks (R4). Reconnect restores every counted (symbol, group) (R5). Status reaches candle subscribers. No new goroutines. |
| VIII. Simplicity | No dependency. One bars group instead of three choices (R1). Same writer and batch (R7). One capacity rule for both groups (R2). |
| Workflow 3 | Contracts updated (001 stream 0.2.0, 005 bars 0.2.0). Feature 001 spec FR-004 amended. Architecture §6, §7.1 and §7.2 updated now, with candles marked *Planned (feature 006)*; tasks flip them to Built. |

## Spec alignment (owner decision needed)

| Spec | Says | Plan does | Why |
|---|---|---|---|
| 006 FR-030 | distinct candles never dropped | Never merged or dropped in practice; a hard backstop of 120 waiting minutes per symbol per client evicts the oldest | Plan input; constitution VII forbids unbounded backlogs. Feature 001's slow-client rule closes a client long before 120 minutes wait (research R7). Either amend FR-030 to name the backstop, or say to drop it |
| 005 FR-004 | exactly five resolutions | Adds `1Min`, explicit windows only | 006 FR-040; amend 005's FR-004 |
| 005 error text | "Use one of 5Min, 30Min, 1Hour, 1Day, 1Week." | Unchanged by default | A 005 handler test asserts it, and the input allows test edits only for the 15-symbol cap. Recommended: add `1Min` and update that one expected string (research R9) |
| 001 FR-022 | every subscribe gets a snapshot | Only subscribes that include `prices` | 006 Assumptions: no snapshot for candles |
| — (addition) | — | `error.channel: "bars"` on a bars `symbol_limit` | The client must know which group was refused; price-only errors are byte-for-byte unchanged |

## Regressions: existing tests that assert the cap

| Test | Asserts | Under 30 subscriptions | Change |
|---|---|---|---|
| `prices/service_test.go` `TestSubscribe_CapsDistinctSymbols` | 15 price symbols accepted; for a second client, an already-held symbol accepted and a 16th refused | 15 × 2 = 30 accepted; the held symbol costs nothing; the 16th would make 32 → refused | **None**: same result |
| `prices/service_test.go` `TestReject_LimitRollsBack` | 405 rollback sends `symbol_limit` and unwants | Same path, now also releasing cost | **None** |
| `sdk/alpaca/stream_test.go` `TestStream_Error405RejectsLimit` (fake `SetLimit(2)`) | A subscribe past the fake's limit gets 405 | The fake counts every channel; with prices only the count is unchanged | **None** |

No other 001 or 005 test refers to the cap. If implementation finds one that must change, it stops and asks.

## Project structure

### Documentation

```text
specs/006-live-bars/
├── spec.md  plan.md  research.md  data-model.md  quickstart.md
├── contracts/README.md                                  → the two updated contracts
└── tasks.md                                             (next: /speckit-tasks)

specs/001-live-quotes/contracts/stream.asyncapi.yaml      EDITED (0.3.0: channels incl. quotes, bars, symbol_limit meaning)
specs/001-live-quotes/spec.md                             EDITED (FR-004 amended)
specs/005-price-history/contracts/bars.openapi.yaml       EDITED (0.2.0: 1Min)
specs/00-architecture.md                                  EDITED (§6 1Min; §7.1 capacity; §7.2 candles; §7.4)
```

### Source (`backend-service/`)

```text
sdk/alpaca/
├── models.go               EDIT  StreamSubscribe/StreamSubscription: Bars, UpdatedBars, DailyBars (omitempty on
│                                 subscribe); StreamBar {S,o,h,l,c,v,vw,n,t}; Bar
├── stream.go               EDIT  BarKind; BarHandler (optional); SubscribeBars/UnsubscribeBars; wantedBars,
│                                 appliedBars; request.group; b/u/d routing; bars rejections
├── alpacatest/stream.go    EDIT  bar lists in replies; SubscribedBars(); SetLimit over all channels; b/u/d frames
├── stream_test.go          EDIT  new tests only
└── mocks/                  REGEN

services/trading/internal/prices/
├── model.go                EDIT  Channel, BarKind, Bar; Rejection.Channel; Stats.Bars/BarsSymbols/Subscriptions
├── dto.go                  EDIT  clientMessage.Channels; barDTO, barsMessage; errorMessage.Channel (omitempty)
├── repository.go           EDIT  WantBars/UnwantBars
├── service.go              EDIT  maxUpstreamSubscriptions, cost, used; admission per group; barState;
│                                 SubscribeBars/UnsubscribeBars; Drop for both; ApplyBar; rollback per group;
│                                 backfill confirms candle symbols; shared unavailable
├── hub.go                  EDIT  barIndex, TrackBars/UntrackBars, PublishBar, pendingBars + bounds;
│                                 flush control → bars → quotes; Unavailable over both indexes; SendChannelError
├── handler.go              EDIT  channels parsing; prices then bars dispatch
├── consumer.go             EDIT  upstream consumer implements alpaca.BarHandler; stats fields
├── *_test.go               EDIT  new tests only
└── mocks/                  REGEN

services/trading/internal/bars/
└── model.go                EDIT  Res1Min; new cases in query_test.go, window_test.go, handler_test.go
```

## Design

### Capacity (`prices/service.go`), research R2

- **State.** `used int`, plus `cost(ChannelPrices) = 2` and `cost(ChannelBars) = 3`. The price map (`symbols`) and the new `bars` map hold the reference counts.
- **`admit(group, sym)`** (under `mu`):
  - charge `cost` when the (symbol, group) is new and `used + cost ≤ 30`;
  - refuse when it doesn't fit;
  - otherwise (already counted) it's free.
- **Price subscribes.** `Subscribe` replaces `len(s.symbols) >= maxUpstreamSymbols` with `admit(ChannelPrices, sym)`. Its loop, order, snapshot and return value are unchanged.
- **Release.** `unsubscribe`, `Drop`, `UnsubscribeBars` and the 405 rollback release cost on 1→0.
- **Debug check.** The invariant `used == 2·|symbols| + 3·|bars|` is asserted in tests, not in production code.
- **Order between groups.** One client message is handled prices first, then bars (research R8), so its prices take room first.

### Upstream (`sdk/alpaca/stream.go`), research R1 and R5

- `SubscribeBars`/`UnsubscribeBars` change `wantedBars` and wake the loop.
- `nextRequest` handles both groups: prices removals, bars removals, prices additions, bars additions. One request is in flight.
- `handleReply`:
  - `applied` comes from `trades` and `appliedBars` from `bars`;
  - symbols of a bars subscribe that are missing from the reply → `OnBarsRejected(…, RejectInvalid)`;
  - 400 and 405 reject the in-flight request's group.
- `read`: `b`, `u` and `d` → `StreamBar` → `bh.OnBar` when the handler implements `BarHandler`. Without it they are skipped.
- Reconnect: both applied sets start empty, so everything wanted is resubscribed.

### Service: candles (`prices/service.go`), research R4 and R6

- **`SubscribeBars(clientID, symbols) (refused)`:**
  - admission per symbol;
  - 0→1 → `barState`, `repo.WantBars`;
  - an unavailable symbol is reset;
  - `hub.TrackBars`;
  - no snapshot.
- **`UnsubscribeBars`:** symbols the client doesn't hold are ignored.
- **`ApplyBar(b)`:**
  - not held → ignore;
  - mark confirmed and clear unavailable;
  - a daily candle older than `lastDaily` → drop;
  - otherwise `hub.PublishBar`;
  - count it.
- **`Reject(r)`** carries a channel. Limit → roll back that group and tell each holding client: prices through `SendError(symbol_limit, …)` exactly as today, so `TestReject_LimitRollsBack` stays as it is; bars through `SendChannelError(symbol_limit, …, "bars")`. Invalid → unavailable on both groups.
- **Backfill:** one snapshots call for the price symbols it already needs, plus unconfirmed, available bars symbols. Present → confirmed. Absent for 5 completed runs → unavailable, with one `hub.Unavailable`.

### Hub (`prices/hub.go`), research R7

- `TrackBars`/`UntrackBars` maintain `barIndex` and `client.barSymbols`. Untracking deletes the symbol's waiting candles.
- `PublishBar` puts the candle into `pendingBars[{symbol, kind, time}]` for each tracking client, applying the bounds.
- `Unavailable` reaches both indexes, one message per client.
- `flush(withQuotes)` takes control, candles and quotes under one lock, and writes control → `bars` → `quotes`.
- `SendChannelError` sits beside `SendError`, so feature 001's calls and their mock expectations stay as they are.

### Handler (`prices/handler.go`), research R8

- **`channels`:**
  - absent → `[prices]`;
  - empty, not a string array, or unknown → `bad_request`, and nothing in the message is processed.
- **Dispatch.** After `normalize` (unchanged, one `invalid_symbol`):
  - prices → today's path;
  - bars → `SubscribeBars`/`UnsubscribeBars`, and refused symbols → `SendChannelError(symbol_limit, refused, "bars")`.

### Consumer (`prices/consumer.go`)

- The upstream consumer implements `alpaca.BarHandler`.
- `OnBar` → `svc.ApplyBar`. Kinds map as `b`/`u` → minute (`u` revised) and `d` → daily, with the daily time set to New York midnight from the consumer's location.
- `OnBarsRejected` → `svc.Reject` with `ChannelBars`.
- The stats line gains `bars`, `bars_symbols` and `subscriptions`.

### History (`bars`), research R9

`Res1Min` is added to `Resolution.Duration()`; everything else follows from `Duration()`. The repository already passes the resolution string as Alpaca's timeframe.

## Tests

| Area | File | Covers |
|---|---|---|
| Capacity | `prices/service_test.go` | 15 price symbols = 30 accepted, a 16th refused; 13 price + 1 bars symbol (26 + 3 = 29) accepted, then a price symbol refused (31); exactly 30 accepted (27 + 3); partial fit in one message (accepted ones processed, rest listed); an already-counted symbol free for a second client; release on unsubscribe and on `Drop` frees room for the next request; 405 rollback releases cost per group with the right channel; seeded random walk of 1,000 operations keeps `used` = recomputed cost ≤ 30 (SC-003) |
| Upstream groups | `sdk/alpaca/stream_test.go` (fake stream) | bars subscribe sends only `bars`/`updatedBars`/`dailyBars`; prices request JSON unchanged; one request in flight across groups; removals first; bars unsubscribe; missing from reply → `OnBarsRejected` invalid; 405 on bars → limit; reconnect resubscribes both groups; no dial until either is wanted |
| Decoding | `sdk/alpaca/stream_test.go` | `b`, `u`, `d` in mixed frames → `OnBar` with kind and every field; a handler without `BarHandler` behaves as before |
| Candles | `prices/service_test.go` | `ApplyBar` only for held symbols; stale daily dropped; candle confirms and clears unavailable |
| Unavailable | `prices/service_test.go` | candle-only unknown symbol in the same batched snapshots call, unavailable after 5 runs, one message to trackers on both channels, resubscribe resets; known symbol confirmed on run 1 |
| Hub | `prices/hub_test.go` (`synctest`) | bars only to bars trackers; distinct minutes all delivered, sorted; a revised minute replaces its unsent version; sent then revised → both, in order; 121st distinct minute evicts the oldest; latest daily only; order control → bars → quotes; slow client closed by the existing rule |
| Handler | `prices/handler_test.go` (`synctest`) | no `channels` → prices path unchanged; `["bars"]` → `SubscribeBars`, no snapshot; both (prices first); unknown, empty or non-array `channels` → `bad_request`, nothing processed, socket open; bars refusal → `symbol_limit` with `channel: bars`; unsubscribe of a channel not held → no reply, no error |
| Consumer | `prices/consumer_test.go` | `OnBar` mapping: minute, revised, daily → New York midnight across a DST change; `OnBarsRejected`; stats fields |
| History | `bars/query_test.go`, `window_test.go`, `handler_test.go` | `1Min` with a window → OK; `period` + `resolution=1Min` → `invalid_query`; 2,000 minutes OK, 2,001 → `window_too_large`; rounding to the minute; reuse ≤ 1 minute while reaching now |
| Regressions | all | every 001 and 005 test passes; see *Regressions* (none edited) |

## Order of work

1. `bars`: `Res1Min`, tests first. Independent of everything else.
2. Capacity in `prices/service.go` (prices group only), tests first. All 001 tests must still pass.
3. `sdk/alpaca` models and the fake stream's bar support.
4. `stream.go` groups, decoding and `BarHandler`, tests first.
5. `prices` model, DTOs and repository for bars.
6. Service bars: `SubscribeBars`, `ApplyBar`, per-group rollback, tests first; then backfill confirmation and shared unavailable.
7. Hub candles and bounds, tests first.
8. Handler `channels`, tests first.
9. Consumer mapping and stats, tests first. `make run` starts with no stream connection.
10. Check the contracts against the code.
11. Architecture §7.2 and §7.4: *Planned* → *Built*.
12. Final gate: `make generate`, `gofmt -l .` (prints nothing), `make vet`, `make build`, `make test`, `make test-db`.
13. Quickstart §4 live checks, only with the owner's approval.

## Complexity tracking

No new constitution exceptions; feature 001's exceptions 1 and 2 still apply unchanged.

## Amendment 2026-12-20: trades-only prices (owner decision)

The owner asked for 30 live price symbols instead of 15. Alpaca's 30 counts each symbol per channel, so prices now subscribe to `trades` only, and `quotes` is a separate opt-in channel (`"channels":["quotes"]`, which also subscribes prices). Tasks T042–T048.

Existing tests changed with the owner's approval:
- `sdk/alpaca/stream_test.go`: `wantAction` and the fixed request and reply frames expect trades only; `TestStream_AuthThenSubscribesBothChannels` is renamed `TestStream_AuthThenSubscribesTrades`; `TestStream_Error405RejectsLimit` uses a limit of 1.
- `prices/service_test.go`: `TestSubscribe_CapsDistinctSymbols` (30 stream, the 31st is polled, not refused); `TestReject_LimitRollsBack` becomes `TestReject_LimitDemotesToPolled`.
- `bars/query_test.go`: the "1Min is not offered" case uses `15Min`; `bars/handler_test.go` expects `1Min` in the `invalid_resolution` message.

Trade-offs:
- Lists no longer get live bid and ask, and a symbol with no trade yet gets its first price from the 2 s backfill instead of the quote midpoint.
- A polled symbol updates at most every 2 s, from the snapshots API: one batched call per run, so at most 30 calls a minute, the budget feature 001 already reserved for the backfill (001 research R7).
- Promotion runs after unsubscribes and disconnects, not after a 405, so a lower real limit can't bounce symbols between stream and poll.
