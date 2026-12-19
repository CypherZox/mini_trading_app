# Quickstart: 006 Live candles and subscription capacity

How to check the feature end to end, and the rules the app uses to turn live candles into chart candles. Messages: [`stream.asyncapi.yaml`](../001-live-quotes/contracts/stream.asyncapi.yaml) (0.2.0). History: [`bars.openapi.yaml`](../005-price-history/contracts/bars.openapi.yaml) (0.2.0). Types: [`data-model.md`](./data-model.md).

## 1. Automated checks (no Alpaca)

From `backend-service/`:

```sh
make generate && gofmt -l . && make vet && make build && make test   # make test runs go test -race ./...
make test-db
```

All feature 001 and 005 tests must pass. None needs editing: the one test asserting the old cap (15 symbols accepted, the 16th refused) gives the same result under the 30-subscription rule (plan *Regressions*). The new tests use the fake stream in `sdk/alpaca/alpacatest` and `testing/synctest`; none connects to Alpaca.

## 2. Client rules (for the frontend)

### Subscribing

The server has 30 market-data subscriptions shared by everyone. A symbol costs 2 on `prices` and 3 on `bars`.
- **Candles only on the detail screen.** On focus, send `{"type":"subscribe","symbols":[S],"channels":["prices","bars"]}` (5). On blur, send the matching `unsubscribe`.
- **Lists subscribe to visible rows only** (2 each). Send `subscribe` for rows that come into view, and `unsubscribe` when they leave view or the screen loses focus. In React Native, a `FlatList`'s `onViewableItemsChanged` gives the visible rows, and the navigation focus events give blur.
- **`symbol_limit`**: show those rows with their REST price and no live updates, and retry later (for example, on the next viewability change). When `channel` is `"bars"`, the chart falls back to live prices only.
- **No `channels` field** means prices, exactly as before.

### Merge rules

These run in the app's socket layer, in plain TypeScript, outside React (architecture §7.3). They turn minute and daily candles into the chart's current candle at any resolution. A candle is `{ time, open, high, low, close, volume, tradeCount, vwap }`, with times in Unix seconds.

**Keep candles keyed by time.** Store minute candles per symbol in a map keyed by `time`.
- A candle with `revised: true` **replaces** the entry with the same `time`, or is added if there isn't one.
- A non-revised candle for a time already held also replaces it, because the latest one received wins.
- Never sum two versions of the same minute.

**Intraday candle (5Min, 30Min, 1Hour) = combine the minutes in its bucket.** The bucket is `[start, start + size)`.

| Field | Rule |
|---|---|
| `time` | Bucket start |
| `open` | `open` of the earliest minute |
| `high` | max of `high` |
| `low` | min of `low` |
| `close` | `close` of the latest minute |
| `volume` | Σ `volume` |
| `tradeCount` | Σ `tradeCount` |
| `vwap` | Σ(`vwap` × `volume`) ÷ Σ`volume`; if Σ`volume` is 0, the latest minute's `vwap` |

- **When the chart opens**, the history response's last bar may be the current bucket, only partly done. Replace it with the bucket built from minutes:
  1. Load `1Min` history from the bucket start to now (explicit window).
  2. Add the buffered live minutes, keyed by time.
  3. Combine.
- **Gaps stay gaps.** A minute with no trades has no candle, so a bucket with no minutes has no candle.

**Daily (1Day) candle = the latest `daily` candle**, keyed by its `time` (New York midnight, the same key as history's `1Day` bars). It replaces today's bar from history.

**Weekly (1Week) candle = combine the week's daily candles** with the same rules as the intraday table: history's daily bars for the earlier days, plus the latest live `daily` for today. The week starts on Monday at New York midnight, as in history.

**Between minute candles, the live price (feature 001 `quotes`) moves only the open minute.** The open minute is the one that has started and hasn't received its candle yet.
- `close` = the price; `high` = max(high, price); `low` = min(low, price).
- When it is the first price in that minute: `open = high = low = close = price`.
- Volume, trade count and VWAP are never changed by prices.
- When that minute's candle arrives, it replaces the price-built minute entirely.

**Reconnects.** After `status: reconnecting` → `live`, minutes that ended during the outage are not replayed. Reload `1Min` history from the last minute the app holds to now, then continue.

## 3. Local run (no stream connection)

```sh
make run PORT=<free port>
```

- The server starts, and no Alpaca connection is opened (none is wanted).
- `GET /v1/instruments/AAPL/bars?resolution=1Min&from=<t-600>&to=<t>` with a valid token returns `resolution: "1Min"` and at most 10 points, oldest first.
- `?period=1D&resolution=1Min` → 400 `invalid_query`.
- A 1Min window over 2,000 minutes → 400 `window_too_large`.
- The bars REST call uses Alpaca's data API, not the stream, so it can run while another stream connection is open.

## 4. Live checks against Alpaca (owner approval first)

These open the account's **only** stream connection (error 406 for anything else connected on the same keys). Run them once, with nothing else streaming, during market hours. Never print keys.

1. **Limit counting (research R2).** Subscribe `bars`, `updatedBars` and `dailyBars` for *n* symbols, together with trades and quotes for *m* symbols:
   - Find where 405 starts, and confirm that each candle channel counts once per symbol (`barsCost = 3`).
   - If it counts less, lower `barsCost`.
2. **Daily time (research R3).** Note a `d` element's `t`, and confirm the server sends it as New York midnight, equal to the `time` of today's `1Day` history bar.
3. **Live equals history (spec SC-002).** For 10 consecutive minutes of AAPL candles received by a client, compare each (after any `revised`) with `1Min` history for the same minutes, fetched two minutes later. Every field should match.
4. **Corrections.** Over 30 minutes, count `revised: true` candles. Each must have the time of an earlier minute.
5. **Capacity.** With one client holding 13 price symbols and one bars symbol (29), one more price subscribe gets `symbol_limit`, and Alpaca never answers 405.
6. **Channels.** A client on `["prices"]` gets no `bars` messages. A client on `["bars"]` gets no `snapshot` and no `quotes`. A third client on both gets both.

Record the results of checks 1 and 2 in research.md (R2, R3) and mark them **checked**.
