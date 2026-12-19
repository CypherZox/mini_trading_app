# Data model: 006 Live candles and subscription capacity

Everything is in memory; nothing goes to PostgreSQL. This extends feature 001's [`data-model.md`](../001-live-quotes/data-model.md) and feature 005's resolutions.

## Domain types (`services/trading/internal/prices`)

### Channel (channel group)

| Value | Client spelling | Upstream channels (inside `sdk/alpaca` only) | Cost |
|---|---|---|---|
| `ChannelPrices` | `"prices"` (default) | `trades`, `quotes` | 2 |
| `ChannelBars` | `"bars"` | `bars`, `updatedBars`, `dailyBars` | 3 |

`ChannelPrices` is the zero value. `Rejection` gains a `Channel` field, so feature 001's existing `Rejection{Symbols, Reason}` literals still mean prices.

### BarKind

`BarMinute` (`"minute"`) or `BarDaily` (`"daily"`).

### Bar

| Field | Type | Rule |
|---|---|---|
| `Symbol` | string | Upper-case, as subscribed |
| `Kind` | BarKind | `b` and `u` → minute; `d` → daily |
| `Time` | time.Time | Minute: Alpaca's `t`. Daily: New York midnight of the day containing `t` (research R3) |
| `Open`, `High`, `Low`, `Close` | float64 | `o`, `h`, `l`, `c`, unchanged |
| `Volume` | int64 | `v` |
| `TradeCount` | int64 | `n` |
| `VWAP` | float64 | `vw` |
| `Revised` | bool | true only for `u` |

Decoding is the only check; values are forwarded unchanged (spec FR-025). An element that fails to decode is skipped, as trades and quotes are.

### Capacity (service)

| Item | Meaning |
|---|---|
| `maxUpstreamSubscriptions = 30` | Replaces `maxUpstreamSymbols = 15` |
| `cost(group)` | prices 2, bars 3 |
| `used` | Σ cost over every upstream (symbol, group) with refs > 0 |

**Invariants:**
- `used ≤ 30`;
- `used` = 2 × |price symbols| + 3 × |bars symbols|;
- a (symbol, group) is charged once, whatever the number of clients.

**Admission** (one message, one group): for each valid symbol in message order:
- already held by this client → nothing;
- counted by another client → refs++, free;
- `used + cost ≤ 30` → charge, refs = 1, want upstream;
- otherwise → refused.

**Release:** refs 1→0 → `used −= cost`, unwant upstream. **405 rollback:** for each symbol of the refused request, release its cost and drop every client's hold on that group (they get `symbol_limit`).

### priceState (feature 001, unchanged) and barState (new; one per symbol with bars refs > 0)

| barState field | Meaning |
|---|---|
| `refs` | Clients holding this symbol's bars group |
| `confirmed` | A candle arrived, or a snapshots response included the symbol (research R6) |
| `attempts` | Completed backfill runs that included it while unconfirmed |
| `lastDaily` | Time of the latest daily candle seen (research R4) |

The service also keeps, per client, the set of bars symbols it holds, next to feature 001's price set.

**Unavailable** is one flag per symbol, shared by `priceState` and `barState` (research R6):

```
bars subscribe 0→1 ──► unconfirmed ──candle or in snapshots──► confirmed
                          │
                          └── absent from 5 runs ──► unavailable (both groups) ──new subscribe on either──► reset
price: no price after 5 runs ──► unavailable (both groups)
refs 1→0 ──► state deleted, cost released, UnwantBars
```

### Stats additions

| Field | Meaning |
|---|---|
| `Bars` | Candles applied since the last read |
| `BarsSymbols` | Symbols on the bars group now |
| `Subscriptions` | `used` now, out of 30 |

`Dropped` also counts stale daily candles and evicted minutes.

## Hub state per client (additions)

| Field | Meaning |
|---|---|
| `barSymbols` | Symbols whose candles the client receives; independent of `symbols` (prices) |
| `pendingBars` | `map[barKey]Bar` with `barKey = {symbol, kind, time}`; the latest version per key |

The hub also keeps `barIndex` (symbol → clients tracking candles).

**Bounds** (research R7): at most 120 minute keys per symbol per client, evicting the oldest; one daily key per symbol (a new day replaces the old).

## Upstream state (`sdk/alpaca/stream.go`, additions)

| Field | Meaning |
|---|---|
| `wantedBars` | Symbols wanted on the bars group, guarded by `mu` like `wanted` |
| `appliedBars` | Per session: the reply's `bars` list |
| `request.group` | prices or bars; one request in flight across both |

## Client messages (contract: [`stream.asyncapi.yaml`](../001-live-quotes/contracts/stream.asyncapi.yaml) 0.2.0)

| Direction | Message | Change |
|---|---|---|
| Client | `subscribe` / `unsubscribe` | Optional `channels: ("prices" \| "bars")[]`, at least 1 item; absent = `["prices"]` |
| Server | `snapshot` | Only when the subscribe includes `prices` |
| Server | `bars` | **New**: `{"type":"bars","data":[BarDTO]}`, in the 100 ms batch, before `quotes` |
| Server | `error` `symbol_limit` | Now means "no room in the 30 subscriptions". `channel: "bars"` when the bars group was refused; absent = prices |
| Server | `unavailable` | Same shape; reaches clients tracking the symbol on either channel |

### BarDTO

| JSON | Type | From |
|---|---|---|
| `symbol` | string | `Bar.Symbol` |
| `kind` | `"minute"` \| `"daily"` | `Bar.Kind` |
| `time` | integer, Unix **seconds** | `Bar.Time` |
| `open`, `high`, `low`, `close` | number | |
| `volume`, `tradeCount` | integer | |
| `vwap` | number | |
| `revised` | boolean | |

Units match feature 005's `points`: seconds, not the milliseconds of `Quote.asOf`.

## Feature 005 addition

`Res1Min = "1Min"`, with `Duration` = 1 minute. It is valid in explicit windows only (research R9).

## Limits

| Limit | Value |
|---|---|
| Upstream subscriptions | 30; prices cost 2, bars cost 3 |
| Symbols per client message | 30, for any channels (feature 001 R15) |
| Waiting minute candles | 120 per symbol per client |
| Waiting daily candles | 1 per symbol per client |
| One-minute history window | 2,000 minutes |
