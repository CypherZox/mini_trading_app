# Data model: 001 Live quotes

All state is in memory, in the `prices` package; nothing is stored in Postgres. Wire shapes (ours and Alpaca's) are in [`dtos.md`](./dtos.md) and [`contracts/stream.asyncapi.yaml`](./contracts/stream.asyncapi.yaml). Rules are in [`research.md`](./research.md).

## Domain types (`internal/prices/model.go`, no JSON tags)

| Type | Fields | Notes |
|---|---|---|
| `Basis` | `BasisTrade`, `BasisQuote` | Which of the two the price is (FR-011) |
| `Source` | `SourceWS`, `SourceAPI` | Where the price came from (FR-012) |
| `Status` | `StatusLive`, `StatusReconnecting`, `StatusUnavailable` | Upstream state sent to clients (Story 3) |
| `Trade` | `Symbol`, `Price`, `Time`, `Source` | Mapped from a stream `t` message or a snapshot's `latestTrade` |
| `QuoteTick` | `Symbol`, `Bid`, `Ask` (0 = none), `Time`, `Source` | Mapped from a stream `q` message or a snapshot's `latestQuote` |
| `Snapshot` | `Trade *Trade`, `Quote *QuoteTick`, `PreviousClose *float64` | One symbol from the snapshots call; a symbol Alpaca left out is absent from the map |
| `Quote` | `Symbol`, `Price`, `Basis`, `Bid *float64`, `Ask *float64`, `PreviousClose *float64`, `AsOf time.Time`, `Source` | What clients receive (as `dto.go`'s `quoteDTO`, with `sentAt` added when written) |
| `Rejection` | `Symbols []string`, `Reason` (`RejectLimit`, `RejectInvalid`) | Reported by the upstream for one subscribe request (research R2, R3) |

## PriceState (one per symbol with at least one subscriber; `service.go`)

| Field | Type | Rule |
|---|---|---|
| `price` | `float64`, valid when `hasPrice` | FR-011, research R6 |
| `hasPrice` | `bool` | false at creation (FR-010) |
| `basis`, `source` | `Basis`, `Source` | of the current price |
| `asOf` | `time.Time` | of the current price; trades older than it are dropped |
| `bid`, `ask` | `*float64` | from the latest quote; `0` → nil |
| `quoteAsOf` | `time.Time` | quotes older than it are dropped |
| `previousClose` | `*float64` | `prevDailyBar.c` (FR-017) |
| `prevCloseFetched` | `bool` | true after one snapshot included the symbol |
| `attempts` | `int` | completed backfill runs without a price (FR-018) |
| `unavailable` | `bool` | see the state diagram |
| `refs` | `int` | number of clients subscribed (FR-003) |

**Lifecycle**

```text
                 subscribe (refs 0→1)
  (absent) ───────────────────────────────▶ WAITING (no price, attempts 0)
     ▲                                          │  trade / quote midpoint / snapshot
     │ last unsubscribe (refs 1→0)              ▼
     │ (from any state)                       PRICED ─── updates per research R6
     │                                          
  WAITING ── 5th backfill run without a price, or Alpaca rejects it ──▶ UNAVAILABLE
  UNAVAILABLE ── a client subscribes again ──▶ WAITING (attempts 0)
  UNAVAILABLE ── a stream price arrives ──▶ PRICED
```

## Upstream subscription set (`service.go`)

- `wanted`: symbols with `refs > 0` and not refused; at most `maxUpstreamSymbols = 15` (research R2).
- 0→1 adds the symbol to `wanted` and asks the repository's feed to subscribe trades and quotes; 1→0 removes it and asks to unsubscribe. Both calls only record the change; the stream sends it when connected, one request at a time (research R3, R4).
- A rejection with `RejectLimit` rolls back the symbols' refs and sends `symbol_limit` to the clients that asked; `RejectInvalid` marks them unavailable.

## Client (`hub.go`, one per socket)

| Field | Type | Rule |
|---|---|---|
| `id` | `uint64` | assigned by the hub; logged with the request ID, never the user ID |
| `userID` | `string` | from the first `auth`; later `auth` must carry the same user (research R9) |
| `expiresAt` | `time.Time` | from the latest valid token; timer to `token_expired` (FR-030) |
| `symbols` | `set[string]` | what this client is subscribed to (FR-024) |
| `pending` | `map[string]Quote` | latest quote per symbol not yet sent (research R8) |
| `control` | bounded queue, 16 | `snapshot`, `status`, `unavailable`, `error`, in order |
| `state` | `authenticating` → `ready` → `closed` | |

```text
connect ──▶ AUTHENTICATING ──valid auth within 5 s──▶ READY ──▶ CLOSED
                │                                       │
                └── timeout / bad token / other message ┘── token_expired, bad re-auth,
                    → error unauthorized, close 1008        slow client, server stop, client close
```

Closing a client unsubscribes all its symbols (FR-025).

## Limits and timings

| Name | Value | Source |
|---|---|---|
| Upstream symbols | 15 distinct (30 subscriptions) | research R2 |
| Symbols per client message | 30 | research R15 |
| Client message size | 4096 bytes | research R15 |
| Auth deadline | 5 s | FR-028 |
| Quote batch interval | 100 ms | FR-023 |
| Control queue | 16 messages | research R8 |
| Client write timeout | 5 s | research R8 |
| Backfill interval | `QUOTE_BACKFILL_INTERVAL`, default 2 s | FR-014 |
| Backfill call timeout | 5 s | research R7 |
| Attempts before unavailable | 5 | FR-018 |
| Upstream auth wait | 10 s | research R4 |
| Reconnect delay | full jitter, 1 s × 2^n, cap 60 s | research R4 |
| Stats log | every 60 s | research R13 |

## Errors and close codes (client socket)

| Situation | Message | Close |
|---|---|---|
| Malformed JSON, unknown `type`, > 30 symbols | `error bad_request` | stays open |
| Symbol fails the format check | `error invalid_symbol`, `symbols` | stays open |
| Upstream cap reached | `error symbol_limit`, `symbols` | stays open |
| Missing/late/invalid/expired token; other message before `ready`; re-auth as another user | `error unauthorized` | 1008 `unauthorized` |
| Token expired without a fresh one | `error token_expired` | 1008 `token_expired` |
| Control queue full or write timeout | none | 1008 `slow_client` |
| Message over 4096 bytes | none | 1009 (library) |
| Server shutting down | none | 1001 |
