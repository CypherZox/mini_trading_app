# Contracts: Interactive Stock Detail Candlestick Chart

Backend contracts stay authoritative and are not copied:

| Source | Use |
|---|---|
| [`../../../../specs/005-price-history/contracts/bars.openapi.yaml`](../../../../specs/005-price-history/contracts/bars.openapi.yaml) | `GET /v1/instruments/{symbol}/bars`, periods, windows, `hasMore` |
| [`../../../../specs/001-live-quotes/contracts/stream.asyncapi.yaml`](../../../../specs/001-live-quotes/contracts/stream.asyncapi.yaml) | AsyncAPI 0.3.0 stream, channels, `bars`, `symbol_limit` |
| [`../../../../specs/006-live-bars/quickstart.md`](../../../../specs/006-live-bars/quickstart.md) §2 | Client merge, subscribe and reconnect rules |
| [`../../../../specs/006-live-bars/contracts/README.md`](../../../../specs/006-live-bars/contracts/README.md) | Which existing contracts feature 006 extended |
| [`../../../../specs/00-architecture.md`](../../../../specs/00-architecture.md) §§6–8 | History, live join, state ownership |

Frontend contracts for this feature:

| File | Contents |
|---|---|
| [history.md](./history.md) | Period query reuse and explicit window queries |
| [stream.md](./stream.md) | Channel demand and decoded live messages |
| [chart.md](./chart.md) | Coordinator, renderer bridge and detail screen |

Existing frontend history hook: [`../../../010-price-history/contracts/price-history.md`](../../../010-price-history/contracts/price-history.md).
