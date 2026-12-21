# Contracts: 006 Live candles

This feature extends two existing contracts rather than adding new ones:

| Contract | Change |
|---|---|
| [`../../001-live-quotes/contracts/stream.asyncapi.yaml`](../../001-live-quotes/contracts/stream.asyncapi.yaml) (0.3.0) | Optional `channels` on `subscribe`/`unsubscribe`: `prices` (default; trades), `quotes` (live bid and ask; subscribes prices too) and `bars`; new server message `bars` with schema `Bar`; `symbol_limit` now means the 30 upstream subscriptions are in use (prices cost 1 per symbol, quotes 1, bars 3), is sent only for quotes and bars, and names the channel; prices past the limit are polled, never refused; snapshot only when prices or quotes are subscribed; `unavailable` reaches every channel |
| [`../../005-price-history/contracts/bars.openapi.yaml`](../../005-price-history/contracts/bars.openapi.yaml) (0.2.0) | `Resolution` gains `1Min`, accepted in explicit windows only |

Every feature 001 and 005 message and response a current client can receive is unchanged.
