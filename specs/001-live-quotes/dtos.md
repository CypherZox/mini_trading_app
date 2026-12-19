# Feature 001: DTOs

Two groups:
1. **Alpaca DTOs**: live only in `backend-service/sdk/alpaca`. Field names match Alpaca exactly.
2. **Our DTOs**: what clients see on `/v1/stream`. camelCase, never Alpaca field names.

Sources: Alpaca's [streaming market data](https://docs.alpaca.markets/us/docs/streaming-market-data) and [latest quotes](https://docs.alpaca.markets/us/reference/stocklatestquotes-1) docs, plus real responses captured on 2026-12-17.

> ⚠️ Alpaca's docs define the quote fields (on the snapshots reference page) but don't show the latest-quotes response wrapper. The shapes below follow the documented quote example and real responses. Before writing tests, check one live `quotes/latest` response in Insomnia, including what happens to a symbol with no quote (it is expected to be **left out** of the map).

## 1. Alpaca: stream (`wss://stream.data.alpaca.markets/v2/iex`)

Every server frame is a **JSON array**. Control messages (`success`, `subscription`, `error`) arrive as arrays of one element. Data messages can hold several elements.

### Client → Alpaca

```json
{"action":"auth","key":"<ALPACA_API_KEY>","secret":"<ALPACA_SECRET_KEY>"}
{"action":"subscribe","quotes":["AAPL","NVDA"]}
{"action":"unsubscribe","quotes":["AAPL"]}
```

### Alpaca → client

| `T` | Example | Meaning |
|---|---|---|
| `success` | `{"T":"success","msg":"connected"}` | Connected |
| `success` | `{"T":"success","msg":"authenticated"}` | Authenticated |
| `subscription` | `{"T":"subscription","trades":[],"quotes":["AAPL"],"bars":[], …}` | The **full** current subscription list, sent after every subscribe or unsubscribe |
| `error` | `{"T":"error","code":406,"msg":"connection limit exceeded"}` | See codes below |
| `q` | see below | Quote |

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

type StreamQuote struct {
	T           string    `json:"T"` // "q"
	Symbol      string    `json:"S"`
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

## 2. Alpaca: latest quotes (REST)

```
GET https://data.alpaca.markets/v2/stocks/quotes/latest?symbols=AAPL,NVDA&feed=iex
Headers: APCA-API-KEY-ID, APCA-API-SECRET-KEY
```
- `feed=iex` is always sent (the free plan's feed).
- `currency` is optional and defaults to USD; we don't send it.

```json
{
  "quotes": {
    "NVDA": { "ap": 135.1, "as": 100, "ax": "V", "bp": 134.72, "bs": 300, "bx": "V",
              "c": ["R"], "t": "2026-12-17T14:49:38.005439603Z", "z": "C" }
  }
}
```
The map is keyed by symbol; each value is a quote without `T` and `S`.

```go
type LatestQuotesResponse struct {
	Quotes   map[string]Quote `json:"quotes"`
	Currency string           `json:"currency,omitempty"`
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

## 3. Ours: `/v1/stream`

Follows `00-architecture.md` §7.2, with three fields added for this feature: `bid`, `ask` and `source`.

### Client → server
```json
{"type":"auth","token":"..."}
{"type":"subscribe","symbols":["AAPL","NVDA"]}
{"type":"unsubscribe","symbols":["AAPL"]}
```

### Server → client
```json
{"type":"ready"}
{"type":"snapshot","data":[Quote]}
{"type":"quotes","data":[Quote]}
{"type":"status","upstream":"live"}          // "live" | "reconnecting" | "unavailable"
{"type":"error","code":"symbol_limit","message":"…","symbols":["XYZ"]}
```

**Error codes:** `bad_request`, `unauthorized`, `symbol_limit`.

### Quote

```ts
type Quote = {
  symbol: string;
  price: number;              // midpoint of bid and ask (spec FR-011)
  bid: number | null;         // null when Alpaca sends 0
  ask: number | null;
  previousClose: number | null; // always null in this feature
  asOf: number;               // ms since epoch, Alpaca's `t`
  sentAt: number;             // ms since epoch, when we sent it
  source: "ws" | "api";       // where this price came from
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
	Type     string   `json:"type"`               // "ready" | "snapshot" | "quotes" | "status" | "error"
	Data     []Quote  `json:"data,omitempty"`
	Upstream string   `json:"upstream,omitempty"` // on "status"
	Code     string   `json:"code,omitempty"`     // on "error"
	Message  string   `json:"message,omitempty"`
	Symbols  []string `json:"symbols,omitempty"`
}

type Source string

const (
	SourceWS  Source = "ws"
	SourceAPI Source = "api"
)

type Quote struct {
	Symbol        string   `json:"symbol"`
	Price         float64  `json:"price"`
	Bid           *float64 `json:"bid"`
	Ask           *float64 `json:"ask"`
	PreviousClose *float64 `json:"previousClose"`
	AsOf          int64    `json:"asOf"`
	SentAt        int64    `json:"sentAt"`
	Source        Source   `json:"source"`
}
```

## 4. Mapping (in the repository layer)

| Ours | From an Alpaca quote |
|---|---|
| `symbol` | `S` (stream) or the map key (REST) |
| `bid` / `ask` | `bp` / `ap`; `0` becomes `null` |
| `price` | `(bp + ap) / 2`; one side `0` → the other side; both `0` → no price |
| `asOf` | `t` in ms |
| `source` | `ws` for stream quotes, `api` for `quotes/latest` |

## 5. Configuration

| Variable | Where | Default |
|---|---|---|
| `ALPACA_API_KEY` | `.env` | none (required) |
| `ALPACA_SECRET_KEY` | `.env` | none (required) |
| `ALPACA_DATA_URL` | `.env` | `https://data.alpaca.markets` |
| `ALPACA_STREAM_URL` | `.env` | `wss://stream.data.alpaca.markets/v2/iex` |
| `QUOTE_BACKFILL_INTERVAL` | `.env` | `2s` |

The two URL variables exist so contract tests can point the backend at a fake Alpaca. Add all five, without values, to `.env.example`.
