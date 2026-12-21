# Contract: Chart Stream Channels

Backend shape: AsyncAPI 0.3.0 in [`../../../../specs/001-live-quotes/contracts/stream.asyncapi.yaml`](../../../../specs/001-live-quotes/contracts/stream.asyncapi.yaml). This file states only the frontend obligations.

## Client messages

Existing `auth` is unchanged.

```text
subscribe   { type, symbols, channels? }
unsubscribe { type, symbols, channels? }
```

| `channels` | Meaning |
|---|---|
| omitted | `['prices']`, same as today |
| `prices` | Last trade / snapshot prices |
| `quotes` | Live bid and ask. Backend also subscribes prices |
| `bars` | Minute and daily candles. No snapshot and no acknowledgement |

At most 30 symbols per message. Removals are sent before additions. One authenticated socket remains.

## Server messages the chart needs

| Type | Frontend use |
|---|---|
| `quotes` / `snapshot` | Header price, and provisional open-minute prices for the focused detail symbol |
| `bars` | Authoritative minute and daily candles |
| `status` | Already stored as upstream state. Coordinator treats `reconnecting → live` as recovery |
| `unavailable` | History-only or unknown symbol. Chart stays on REST history |
| `error` `symbol_limit` | Read `channel`. Quotes refusal leaves prices and bars. Bars refusal leaves prices and history |

Decoded live candle:

```text
{ symbol, kind: 'minute' | 'daily', time, open, high, low, close, volume, tradeCount, vwap, revised }
```

`time` is Unix seconds. Unknown types stay ignored. Malformed known messages stay protocol errors.

## Demand

| Consumer | Acquire |
|---|---|
| List row | prices for visible symbols |
| Focused detail | prices, quotes and bars for that one symbol |
| Detail blur or unmount | release that consumer's channels |

Rules:

- Union demand across consumers.
- If a list row still needs prices, detail release unsubscribes only `quotes` and `bars`.
- Unsubscribing `prices` also drops quotes on the backend.
- Changing chart period does not change demand.
- Refused optional channels are retried on the next detail focus, not in a tight loop.
- Prices past the shared 30-subscription cap stay usable through the backend polling fallback.
