# Feature 001: DTOs

Two groups:
1. **Alpaca DTOs**: live only in `backend-service/sdk/alpaca`. Field names match Alpaca exactly.
2. **Our DTOs**: what clients see on `/v1/stream`. camelCase, never Alpaca field names.

Sources: Alpaca's [streaming market data](https://docs.alpaca.markets/us/docs/streaming-market-data) and [snapshots](https://docs.alpaca.markets/us/reference/stocksnapshots-1) docs, plus real responses captured on 2026-12-17 (stream) and 2026-12-19 (snapshots).

> ⚠️ Not yet confirmed against a live stream: how Alpaca reports a symbol it rejects in a subscription (an `error` element, or a `subscription` list that leaves the symbol out). Check one live subscribe with an invalid symbol before writing tests for FR-018's "rejected" path. Also confirm whether the 30-symbol limit (FR-004) counts a symbol once when it is on both `trades` and `quotes`.

## 1. Alpaca: stream (`wss://stream.data.alpaca.markets/v2/iex`)

Every server frame is a **JSON array**. Control messages (`success`, `subscription`, `error`) arrive as arrays of one element. Data messages can hold several elements, trades and quotes mixed.

### Client → Alpaca

```json
{"action":"auth","key":"<ALPACA_API_KEY>","secret":"<ALPACA_SECRET_KEY>"}
{"action":"subscribe","trades":["AAPL","NVDA"],"quotes":["AAPL","NVDA"]}
{"action":"unsubscribe","trades":["AAPL"],"quotes":["AAPL"]}
```

### Alpaca → client

| `T` | Example | Meaning |
|---|---|---|
| `success` | `{"T":"success","msg":"connected"}` | Connected |
| `success` | `{"T":"success","msg":"authenticated"}` | Authenticated |
| `subscription` | `{"T":"subscription","trades":["AAPL"],"quotes":["AAPL"],"bars":[], …}` | The **full** current subscription list, sent after every subscribe or unsubscribe |
| `error` | `{"T":"error","code":406,"msg":"connection limit exceeded"}` | See codes below |
| `t` | see below | Trade |
| `q` | see below | Quote |

**Trade (`T: "t"`)**

| Field | Type | Meaning |
|---|---|---|
| `T` | string | `"t"` |
| `S` | string | Symbol |
| `i` | int64 | Trade ID |
| `x` | string | Exchange code (`V` = IEX) |
| `p` | number | Trade price |
| `s` | uint32 | Trade size |
| `c` | string[] | Trade condition codes |
| `z` | string | Tape |
| `t` | string | RFC 3339 timestamp, nanosecond precision |

**Quote (`T: "q"`)**

| Field | Type | Meaning |
|---|---|---|
| `T` | string | `"q"` |
| `S` | string | Symbol |
| `bx` | string | Bid exchange code (`V` = IEX) |
| `bp` | number | Bid price; `0` means no active bid |
| `bs` | uint32 | Bid size |
| `ax` | string | Ask exchange code |
| `ap` | number | Ask price; `0` means no active ask |
| `as` | uint32 | Ask size |
| `c` | string[] | Quote condition codes |
| `z` | string | Tape (`A` NYSE-listed, `B` other, `C` Nasdaq-listed) |
| `t` | string | RFC 3339 timestamp, nanosecond precision |

**Error codes:** 400 invalid syntax · 401 not authenticated · 402 auth failed · 403 already authenticated · 404 auth timeout · 405 symbol limit exceeded · 406 connection limit exceeded · 407 slow client · 409 insufficient subscription · 410 invalid subscribe action · 500 internal error.

### Go

```go
package alpaca

import "time"

// Outgoing.
type StreamAuth struct {
	Action string `json:"action"` // "auth"
	Key    string `json:"key"`
	Secret string `json:"secret"`
}

type StreamSubscribe struct {
	Action string   `json:"action"` // "subscribe" | "unsubscribe"
	Trades []string `json:"trades,omitempty"`
	Quotes []string `json:"quotes,omitempty"`
}

// Incoming: decode the frame as []json.RawMessage, read "T", then decode into the matching type.
type StreamEnvelope struct {
	T string `json:"T"`
}

type StreamControl struct {
	T    string `json:"T"`              // "success" | "error"
	Msg  string `json:"msg,omitempty"`
	Code int    `json:"code,omitempty"` // only on "error"
}

type StreamSubscription struct {
	T      string   `json:"T"` // "subscription"
	Trades []string `json:"trades"`
	Quotes []string `json:"quotes"`
	Bars   []string `json:"bars"`
}

type StreamTrade struct {
	T      string `json:"T"` // "t"
	Symbol string `json:"S"`
	Trade
}

type StreamQuote struct {
	T      string `json:"T"` // "q"
	Symbol string `json:"S"`
	Quote
}

// Trade and Quote are shared by the stream (embedded above) and snapshots (section 2).
type Trade struct {
	ID         int64     `json:"i"`
	Exchange   string    `json:"x"`
	Price      float64   `json:"p"`
	Size       uint32    `json:"s"`
	Conditions []string  `json:"c"`
	Tape       string    `json:"z"`
	Timestamp  time.Time `json:"t"`
}

type Quote struct {
	BidExchange string    `json:"bx"`
	BidPrice    float64   `json:"bp"`
	BidSize     uint32    `json:"bs"`
	AskExchange string    `json:"ax"`
	AskPrice    float64   `json:"ap"`
	AskSize     uint32    `json:"as"`
	Conditions  []string  `json:"c"`
	Tape        string    `json:"z"`
	Timestamp   time.Time `json:"t"`
}
```

## 2. Alpaca: snapshots (REST)

```
GET https://data.alpaca.markets/v2/stocks/snapshots?symbols=AAPL,BRK.B,BTCUSD,NOSUCHSYM&feed=iex
Headers: APCA-API-KEY-ID, APCA-API-SECRET-KEY
```
- `feed=iex` is always sent (the free plan's feed).
- `currency` is optional and defaults to USD; we don't send it.

The response is a map keyed by symbol at the **top level**. A symbol Alpaca has no stock data for (`BTCUSD`, `NOSUCHSYM` above) is **left out**, not sent as `null`. Captured 2026-12-19, after hours (note `ap: 0` in `latestQuote`):

```json
{
  "AAPL": {
    "latestTrade":  { "c": ["@","T"], "i": 36012, "p": 337.56, "s": 40, "t": "2026-12-18T21:24:11.366390406Z", "x": "V", "z": "C" },
    "latestQuote":  { "ap": 0, "as": 0, "ax": " ", "bp": 321.54, "bs": 40, "bx": "V", "c": ["R"], "t": "2026-12-18T21:00:01.586835081Z", "z": "C" },
    "minuteBar":    { "c": 337.56, "h": 337.56, "l": 337.56, "n": 1, "o": 337.56, "t": "2026-12-18T21:24:00Z", "v": 40, "vw": 337.56 },
    "dailyBar":     { "c": 337.98, "h": 338.61, "l": 326.41, "n": 36012, "o": 331.88, "t": "2026-12-18T05:00:00Z", "v": 1967658, "vw": 335.710702 },
    "prevDailyBar": { "c": 328.68, "h": 329.885, "l": 324.99, "n": 33793, "o": 326.095, "t": "2026-12-17T05:00:00Z", "v": 2214201, "vw": 328.042717 }
  }
}
```

```go
// SnapshotsResponse is keyed by symbol. Each part can be missing, so each is a pointer.
type SnapshotsResponse map[string]Snapshot

type Snapshot struct {
	LatestTrade  *Trade `json:"latestTrade"`
	LatestQuote  *Quote `json:"latestQuote"`
	MinuteBar    *Bar   `json:"minuteBar"`
	DailyBar     *Bar   `json:"dailyBar"`
	PrevDailyBar *Bar   `json:"prevDailyBar"`
}
```
`Bar` is the existing `sdk/alpaca` bar type from feature 005 (`t`, `o`, `h`, `l`, `c`, `v`, `n`, `vw`).

## 3. Ours: `/v1/stream`

Follows `00-architecture.md` §7.2, with fields added for this feature: `bid`, `ask`, `basis` and `source`, and the `unavailable` message.

### Client → server
```json
{"type":"auth","token":"..."}
{"type":"subscribe","symbols":["AAPL","NVDA"]}
{"type":"unsubscribe","symbols":["AAPL"]}
```
`auth` is the first message (within 5 seconds) and may be sent again with a fresh token at any time (spec FR-028, FR-029).

### Server → client
```json
{"type":"ready"}
{"type":"snapshot","data":[Quote]}
{"type":"quotes","data":[Quote]}
{"type":"status","upstream":"live"}          // "live" | "reconnecting" | "unavailable"
{"type":"unavailable","symbols":["BTCUSD"]}  // sent once per symbol, spec FR-018
{"type":"error","code":"symbol_limit","message":"…","symbols":["XYZ"]}
{"type":"error","code":"token_expired","message":"…"}   // then the socket closes
```

**Error codes:** `bad_request`, `invalid_symbol` (with `symbols`), `unauthorized` (socket closes), `token_expired` (socket closes), `symbol_limit` (with `symbols`).

### Quote

```ts
type Quote = {
  symbol: string;
  price: number;                // last trade; before the first trade, the quote midpoint (spec FR-011)
  basis: "trade" | "quote";     // which of the two `price` is
  bid: number | null;           // latest quote's bid; null when Alpaca sends 0 or no quote yet
  ask: number | null;
  previousClose: number | null; // prevDailyBar.c; null until fetched, or when Alpaca has none
  asOf: number;                 // ms since epoch, Alpaca's `t` of the trade or quote behind `price`
  sentAt: number;               // ms since epoch, when we sent it
  source: "ws" | "api";         // where `price` came from
};
```

```go
package prices

type ClientMessage struct {
	Type    string   `json:"type"`              // "auth" | "subscribe" | "unsubscribe"
	Token   string   `json:"token,omitempty"`
	Symbols []string `json:"symbols,omitempty"`
}

type ServerMessage struct {
	Type     string   `json:"type"`               // "ready" | "snapshot" | "quotes" | "status" | "unavailable" | "error"
	Data     []Quote  `json:"data,omitempty"`
	Upstream string   `json:"upstream,omitempty"` // on "status"
	Code     string   `json:"code,omitempty"`     // on "error"
	Message  string   `json:"message,omitempty"`
	Symbols  []string `json:"symbols,omitempty"`  // on "unavailable" and some errors
}

type Source string

const (
	SourceWS  Source = "ws"
	SourceAPI Source = "api"
)

type Basis string

const (
	BasisTrade Basis = "trade"
	BasisQuote Basis = "quote"
)

type Quote struct {
	Symbol        string   `json:"symbol"`
	Price         float64  `json:"price"`
	Basis         Basis    `json:"basis"`
	Bid           *float64 `json:"bid"`
	Ask           *float64 `json:"ask"`
	PreviousClose *float64 `json:"previousClose"`
	AsOf          int64    `json:"asOf"`
	SentAt        int64    `json:"sentAt"`
	Source        Source   `json:"source"`
}
```

## 4. Mapping (in the repository layer)

| Ours | From Alpaca |
|---|---|
| `symbol` | `S` (stream) or the map key (snapshots) |
| `price`, `basis: "trade"` | trade `p` (stream `t` message, or snapshot `latestTrade`) |
| `price`, `basis: "quote"` | only before the first trade: `(bp + ap) / 2`; one side `0` → the other side; both `0` → no price |
| `bid` / `ask` | latest quote `bp` / `ap`; `0` becomes `null` |
| `previousClose` | snapshot `prevDailyBar.c` |
| `asOf` | `t` of the trade or quote behind `price`, in ms |
| `source` | `ws` for stream messages, `api` for `snapshots` |

## 5. Configuration

| Variable | Where | Default |
|---|---|---|
| `ALPACA_API_KEY` | `.env` | none (required) |
| `ALPACA_SECRET_KEY` | `.env` | none (required) |
| `ALPACA_DATA_URL` | `.env` | `https://data.alpaca.markets` |
| `ALPACA_STREAM_URL` | `.env` | `wss://stream.data.alpaca.markets/v2/iex` |
| `QUOTE_BACKFILL_INTERVAL` | `.env` | `2s` |

The two URL variables exist so contract tests can point the backend at a fake Alpaca. `ALPACA_API_KEY`, `ALPACA_SECRET_KEY` and `ALPACA_DATA_URL` are already in `.env.example` (feature 005); add the other two, without values. The unavailable threshold (5 runs) is a constant, not configuration.
