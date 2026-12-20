# Research: 006 Live candles and subscription capacity

Decisions behind [`plan.md`](./plan.md).

**Evidence labels.**
- **docs**: from Alpaca's "Real-time Stock Data" and "WebSocket Stream" pages, read 2026-12-19.
- **checked**: confirmed against the paper account for feature 001 ([`001-live-quotes/research.md`](../001-live-quotes/research.md)).
- **to check**: needs one live run, with the owner's approval, because it opens the account's only stream connection ([`quickstart.md`](./quickstart.md) §4).

Nothing in the test suite talks to Alpaca.

## R1. Alpaca's candle channels — **docs**

| Channel (subscribe key) | Element `T` | When | Our kind |
|---|---|---|---|
| `bars` | `b` | Right after each minute mark, holding the previous minute's trades; pre-market and after-hours included | `minute`, `revised: false` |
| `updatedBars` | `u` | After a half-minute mark, when a late trade arrived for an already-sent minute; `t` is that minute's start | `minute`, `revised: true` |
| `dailyBars` | `d` | Right after each minute mark once the market opens, holding the day's trades so far | `daily`, `revised: false` |

- **Fields.** Every element has `S`, `o`, `h`, `l`, `c`, `v` (int), `vw`, `n` (int) and `t` (RFC 3339).
- **Subscription reply.** It lists every channel: `trades`, `quotes`, `bars`, `updatedBars`, `dailyBars`, `statuses`, `lulds`, `corrections` and `cancelErrors`.
- **Corrections don't count.** `trades` also brings `corrections` and `cancelErrors`. Feature 001 found these don't count against the limit: 15 symbols on trades and quotes were accepted.
- **No trades, no bar.** A minute with no trades gets no bar.
- **Same feed as history.** The stream is `v2/iex` and feature 005's history uses `feed=iex`, so live candles and history agree (spec FR-026).

**Decision.** The three channels form one **channel group**, `bars`, and always move together. A client can't take minute candles without their corrections, which would leave a wrong candle after a late trade. Daily-only isn't offered either, because nothing in the app needs it.

## R2. Capacity: 30 subscriptions, counted per (symbol, group)

**Facts.**
- 30 subscriptions per account, one per symbol per channel. **Checked** for trades and quotes (16 symbols on both, 32 subscriptions, got 405), and stated by the owner for every channel (spec).
- Whether candle channels count one each is **to check** (quickstart §4.1). The design assumes they do: 3 per symbol.
- **Checked 2026-12-20 (live, IEX stream, market closed; quickstart §4.1).** The 30 covers **`trades` + `quotes` only**:
  - 30 trades accepted, a 31st → 405; 30 trades + 1 quote → 405; 15 quotes + 15 trades accepted, one more quote → 405.
  - With 30 trades held, `bars`, `updatedBars` and `dailyBars` for 31 other symbols (93 channel subscriptions) were all accepted. The candle channels don't count toward the 30; any limit of their own is above 31 symbols and was not found.
  - A 405 leaves the subscription list unchanged, as before.
  - **Consequence:** `cost(bars) = 3` is wrong; candles cost 0 against this limit. Owner decision pending on the fix.

**Decision.**
- **The constant.** `maxUpstreamSubscriptions = 30` replaces `maxUpstreamSymbols = 15`. Group costs *(amended 2026-12-20, owner decision)*: `prices = 1` (trades), `quotes = 1` (quotes, opt-in) and `bars = 3` (bars, updatedBars, dailyBars).
- **When cost is charged.** Each upstream (symbol, group) has a reference count across all clients. Its cost is charged on 0→1 and released on 1→0. A second client, or a second subscribe from the same client, costs nothing.
- **Admission.** One message is admitted symbol by symbol, in the order sent (after deduplication). A symbol is accepted while `used + cost ≤ 30` and refused otherwise. Every symbol in the message is checked, so a later symbol that is already counted, or one that fits after an earlier one was refused, is still accepted.
- **Refusals.** Refused quotes and candles get one `symbol_limit` error listing them, with `"channel":"quotes"` or `"channel":"bars"` (data-model *Client messages*).
- **Prices are polled, not refused** *(owner decision 2026-12-20)*. A price symbol that doesn't fit is accepted and tracked but not wanted upstream. Every backfill run asks the snapshots API for it, and a run publishes it only when its trade is newer. Freed room goes to polled symbols first, first come first served, after every unsubscribe and disconnect. With prices only, 30 symbols stream.
- **A 405 anyway** (the limit or the counting differs): on quotes or bars, the in-flight request's symbols are rolled back for that group; their counts and cost are released, and each client that held them gets `symbol_limit` with the group's channel. On prices, the symbols are polled instead, without an error. No promotion follows a 405, so a lower real limit can't bounce symbols.
- **Unavailable symbols keep their cost.** Feature 001 keeps them subscribed upstream; their counts are released only when clients leave. Freeing them early would let a later request take the room while clients still hold the symbol.

**Why count in the service, not the stream client.** The service already holds the reference counts and answers clients. The stream client must never be asked for more than fits, so that 405 stays an anomaly (spec FR-011).

**Alternatives.**
- A fixed split, such as 12 price symbols plus 2 candle symbols. Rejected: it changes behaviour for price-only clients and wastes room when nobody has a chart open.
- Counting distinct symbols. Rejected: that is the old rule, and it is wrong for candles.

## R3. Times: minute start and day start

**Decision.**
- **Minute candles:** `t` as Unix seconds. Alpaca sends the minute's start (`"2021-02-22T19:15:00Z"` in the docs).
- **Daily candles:** the start of the New York calendar day containing `t`, as Unix seconds. This is how feature 005 reports stock `1Day` bars (architecture §6, "stock days … on New York midnight").

**Rationale.**
- The docs don't show a daily stream `t` (**to check**, quickstart §4.2). Normalising gives the app the same key as history, whatever Alpaca sends.
- This changes the time key only, never a value, so spec FR-025 holds.

**Location.** `prices` loads `America/New_York` once at construction and keeps it in a struct field. Tests inject it. `prices` doesn't import `bars`.

## R4. Versions and ordering

- **Versions, not ticks.** Constitution VII's "ticks older than the latest one are dropped" is about prices. A candle is a version of a fixed interval, and a `u` always refers to an earlier minute. Distinct minutes are never dropped as "old".
- **Version order.** Versions of one minute are ordered by arrival. Alpaca sends `b`, then any `u`, on one connection, so read order is version order.
  - The hub keeps one entry per (symbol, kind, time), so a newer version replaces an unsent older one (spec FR-030, FR-031).
  - A version already sent is followed by the next one in arrival order.
- **Daily.** The service remembers each symbol's latest daily time. A daily candle for an earlier day than one already seen is dropped and counted as `dropped`; this can only happen across a reconnect.

## R5. Upstream (`sdk/alpaca/stream.go`) keeps feature 001's code paths

- **API.** `Stream` gains `SubscribeBars(symbols)` and `UnsubscribeBars(symbols)`. `Subscribe`/`Unsubscribe` keep their signatures and meaning: the prices group. `sdk/alpaca` stays free of our app's channel names; the repository maps them.
- **Candle callbacks on an optional interface.**
  - `BarHandler { OnBar(symbol, BarKind, Bar); OnBarsRejected(symbols, RejectReason) }` is checked once per session with a type assertion.
  - A handler without it, as in every existing stream test, never sees candles. Their decoding is skipped, as today.
  - The generated `StreamHandler` mock is unchanged.
- **State per group.**
  - `wanted` and `wantedBars`.
  - Per session, `applied` (from the reply's `trades`) and `appliedBars` (from the reply's `bars`).
- **Requests.** Still one in flight. A request names its group.
  - Order: prices removals, bars removals, prices additions, bars additions. Symbols are sorted within each.
  - A prices request is byte-identical to today's: the new `StreamSubscribe` fields use `omitempty`.
  - A bars request sets `bars`, `updatedBars` and `dailyBars` to the same list.
- **Reply matching.**
  - A symbol of a bars subscribe that is missing from the reply's `bars` list goes to `OnBarsRejected(…, RejectInvalid)`.
  - 400 rejects the request's symbols as invalid, for its group; 405 rejects them as limit.
  - Other codes end the session, as today.
- **Reconnect.** Both applied sets start empty, so `nextRequest` resubscribes every wanted (symbol, group) (spec edge case). `waitForWanted` waits for either set to be non-empty. `StreamConnected` is reported once neither group has anything pending.

## R6. Unavailable symbols with candles only (spec FR-035)

Feature 001 finds unknown symbols through the snapshots backfill: no price after 5 runs. Alpaca accepts unknown and crypto symbols on the stream without an error, and leaves them out of snapshots (both **checked**, feature 001 R3).

**Decision.** Each candle symbol has a `confirmed` flag, set when a candle arrives or when a snapshots response includes the symbol.
- The 2-second backfill adds unconfirmed, available candle symbols to its single snapshots call, deduplicated with the price symbols it already needs.
- A candle symbol absent from 5 completed runs becomes unavailable. A known stock is confirmed on its first run and never polled for this again.
- **Unavailable is per symbol, shared by both groups.** A symbol that can't get a price can't get candles either.
  - Marking it from either path marks both.
  - One `unavailable` message goes to each client tracking it on any channel, once per client.
  - A new subscription on either group resets it, as in feature 001.

**Alternatives.**
- Waiting for a candle. Rejected: a known stock can go many minutes without an IEX trade after hours.
- Skipping the check. Rejected: the spec requires it.

## R7. Delivery (spec FR-030 to FR-033, constitution VII)

- **Publishing.** `Hub.PublishBar(bar)` writes the candle into each bars-tracking client's `pendingBars`, keyed by (symbol, kind, time), under that client's mutex. It touches memory only, like `Publish` for quotes, so the upstream read loop never waits.
- **Bounds** (plan input):
  - at most 120 minute candles waiting per symbol per client; a 121st *distinct* minute evicts that symbol's oldest waiting minute, counted as `dropped`;
  - one daily candle per symbol (the latest);
  - replacing a version never counts against the bound.
  - The bound is a backstop. Feature 001 closes a client whose write takes more than 5 s, or whose control queue passes 16. At most one minute candle per symbol arrives each minute, plus a few corrections, so a connected client is closed long before it could hold 120 waiting minutes. In practice no distinct candle is ever dropped (spec FR-030; plan *Spec alignment*).
- **Flush.** On each 100 ms tick, the writer takes control messages, candles and quotes under one lock. It writes control, then one `bars` message, then one `quotes` message.
  - Candles are sorted by symbol, then kind (minute before daily), then time.
  - Distinct minutes are separate elements.
  - Nothing pending means nothing written, as today.
- **Why the same tick.** No new goroutine or timer per client. A candle reaches the client within 100 ms of being read, well inside spec SC-001's 5 s. Price batches keep their 100 ms rhythm (SC-006).
- **Alternatives.**
  - The control queue: its 16-item limit would close clients during bursts of corrections, and versions couldn't replace each other.
  - A second writer: a socket allows one.

## R8. Client protocol: `channels`

- **The field.** `subscribe` and `unsubscribe` take an optional `channels`: `"prices"` and/or `"bars"`.
  - Absent → `["prices"]`, so feature 001 clients are unchanged.
  - Present but empty, not a string array, or with an unknown value → `bad_request`, and nothing in the message is processed. Duplicates are ignored.
- **Symbols** are checked once per message. `invalid_symbol` is sent once, whatever the channels.
- **Channels are applied in a fixed order: prices first, then bars.** Each runs the admission of R2 over the valid symbols.
- **prices:** feature 001's path, including its snapshot reply.
- **bars:** `SubscribeBars`, then `symbol_limit` with `"channel":"bars"` for refused symbols. No snapshot.
- **Unsubscribing** a channel or symbol the client doesn't hold is ignored, with no reply (spec input).
- **Disconnect** releases both groups (`Drop`).
- **Snapshots.** A `subscribe` without `prices` gets no snapshot. Feature 001's "every subscribe gets a snapshot" becomes "every subscribe that includes prices"; the contract says so.
- **Errors.** Only a `symbol_limit` for the bars group carries `channel`. Every error a prices-only client can receive is byte-for-byte unchanged.

## R9. History at one-minute resolution (feature 005)

- **The value.** `Res1Min Resolution = "1Min"`, with `Duration()` = 1 minute. The value doubles as Alpaca's timeframe spelling, like the others.
- **Explicit windows only, already.** Only explicit windows read `resolution`, and no `Period` maps to `1Min`. `period=1D&resolution=1Min` is refused today as `invalid_query`, because a period and a resolution can't be combined.
- **Everything else follows from `Duration()`:**
  - rounding to the minute;
  - the cap of 2,000 minutes (33 h 20 min);
  - moving a window that lies in a closed period;
  - cutting at now;
  - reuse while the window reaches now: at most one bar, which is now one minute (005 FR-032).
- **Error text.** The `invalid_resolution` message ("Use one of 5Min, 30Min, …") is asserted word for word by a 005 handler test. The plan input allows existing tests to change only for the 15-symbol cap, so the text stays as it is by default; the contract enum lists `1Min`. Adding `1Min` to the text is an owner choice (plan *Spec alignment*).
- **Rate budget.** One `1Min` call per chart open, cached. The 200 calls a minute budget is unchanged in practice.

## R10. Logging and stats (constitution VI)

- No log line per candle.
- `Stats` gains `Bars` (candles applied), `BarsSymbols` (symbols upstream on the bars group) and `Subscriptions` (upstream subscriptions in use, out of 30). The minute stats line gains `bars`, `bars_symbols` and `subscriptions`. `UpstreamSymbols` keeps its meaning: symbols on the prices group.
- Dropped daily candles and evicted minutes add to `dropped`.
- Each subscription change keeps feature 001's one debug line per request, now naming the group.

## R11. Tests without Alpaca (constitution IV)

- **`alpacatest`, the fake stream.**
  - It records and replies with the `bars`, `updatedBars` and `dailyBars` lists.
  - `SubscribedBars()` reports what is subscribed.
  - `SetLimit(n)` counts every channel's entries. With prices only, the count is what it was, so existing tests behave the same.
  - It can send `b`, `u` and `d` frames.
- **`synctest`** for hub batching and bounds, and for handler `channels`, using feature 001's fake connections.
- **A property-style service test** for spec SC-003: 1,000 random subscribe, unsubscribe and drop calls from 5 clients over 20 symbols and both groups. After every call, the service's count equals the recomputed cost of everything wanted, and never exceeds 30. It uses a seeded `math/rand/v2` source, so failures reproduce.
