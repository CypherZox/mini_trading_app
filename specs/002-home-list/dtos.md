# Feature 002: DTOs

Source: Alpaca's [most actives](https://docs.alpaca.markets/us/reference/mostactives-1.md) reference page, plus the response you captured on 2026-12-17.

## 1. Alpaca: most actives

```
GET https://data.alpaca.markets/v1beta1/screener/stocks/most-actives?by=volume&top=24
Headers: APCA-API-KEY-ID, APCA-API-SECRET-KEY
```

| Param | Type | Values | Default |
|---|---|---|---|
| `by` | string | `volume`, `trades` | `volume` |
| `top` | int32 | 1–100 | 10 |

**Response** (both fields required):

| Field | Type | Meaning |
|---|---|---|
| `last_updated` | string | When the list was computed, RFC 3339 with nanoseconds |
| `most_actives` | array | Top N symbols |
| `most_actives[].symbol` | string | |
| `most_actives[].volume` | int64 | Cumulative volume for the current trading day |
| `most_actives[].trade_count` | int64 | Cumulative trade count for the current trading day |

```json
{
  "last_updated": "2026-12-17T00:59:00.059996474Z",
  "most_actives": [
    { "symbol": "OLB",  "trade_count": 450486,  "volume": 471163510 },
    { "symbol": "NVDA", "trade_count": 3105952, "volume": 308741430 }
  ]
}
```

**Errors:** 400 invalid parameter · 401 missing or invalid keys · 403 plan doesn't cover it · 429 rate limited (see `X-RateLimit-*` headers) · 500.

```go
package alpaca

import "time"

type MostActivesResponse struct {
	LastUpdated time.Time    `json:"last_updated"`
	MostActives []MostActive `json:"most_actives"`
}

type MostActive struct {
	Symbol     string `json:"symbol"`
	Volume     int64  `json:"volume"`
	TradeCount int64  `json:"trade_count"`
}
```

## 2. Ours: `GET /v1/instruments`

```json
{
  "items": [
    {
      "symbol": "NVDA",
      "section": "watchlist",
      "mostActive": { "rank": 3, "volume": 308741430, "tradeCount": 3105952 }
    },
    {
      "symbol": "TSLA",
      "section": "watchlist",
      "mostActive": null
    },
    {
      "symbol": "OLB",
      "section": "most_active",
      "mostActive": { "rank": 1, "volume": 471163510, "tradeCount": 450486 }
    }
  ],
  "mostActiveAsOf": 1797469140059,
  "warnings": []
}
```

| Field | Type | Notes |
|---|---|---|
| `items` | array | At most 24; watchlist first (newest added first), then most active by rank |
| `items[].symbol` | string | |
| `items[].section` | `"watchlist"` \| `"most_active"` | Which part of the list it belongs to |
| `items[].mostActive` | object \| null | `null` for watchlist symbols that aren't in the ranking |
| `mostActiveAsOf` | number \| null | Alpaca's `last_updated` in ms; `null` if the screener was unavailable or not called |
| `warnings` | string[] | `most_active_unavailable` |

```go
package instruments

type Section string

const (
	SectionWatchlist  Section = "watchlist"
	SectionMostActive Section = "most_active"
)

type ListResponse struct {
	Items          []Item   `json:"items"`
	MostActiveAsOf *int64   `json:"mostActiveAsOf"`
	Warnings       []string `json:"warnings"`
}

type Item struct {
	Symbol     string      `json:"symbol"`
	Section    Section     `json:"section"`
	MostActive *MostActive `json:"mostActive"`
}

type MostActive struct {
	Rank       int   `json:"rank"`
	Volume     int64 `json:"volume"`
	TradeCount int64 `json:"tradeCount"`
}
```

Errors use the standard shape from 00-architecture §6. New code for the watchlist routes: `watchlist_full` (409).

## 3. Mapping

| Ours | From |
|---|---|
| `symbol` | `most_actives[].symbol` or the watchlist |
| `mostActive.rank` | 1-based index in `most_actives` |
| `mostActive.volume` / `tradeCount` | `volume` / `trade_count` |
| `mostActiveAsOf` | `last_updated` in ms |
