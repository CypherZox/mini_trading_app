# Contracts: 006 Live candles

This feature extends two existing contracts rather than adding new ones:

| Contract | Change |
|---|---|
| [`../../001-live-quotes/contracts/stream.asyncapi.yaml`](../../001-live-quotes/contracts/stream.asyncapi.yaml) (0.2.0) | Optional `channels` on `subscribe`/`unsubscribe` (default `["prices"]`); new server message `bars` with schema `Bar`; `symbol_limit` now means the 30 upstream subscriptions are in use (prices cost 2 per symbol, bars 3), with `error.channel` on a bars refusal; snapshot only when prices are subscribed; `unavailable` reaches both channels |
| [`../../005-price-history/contracts/bars.openapi.yaml`](../../005-price-history/contracts/bars.openapi.yaml) (0.2.0) | `Resolution` gains `1Min`, accepted in explicit windows only |

Every feature 001 and 005 message and response a current client can receive is unchanged.
