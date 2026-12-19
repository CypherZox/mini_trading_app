package alpaca

import "time"

// MostActivesResponse is the body of GET /v1beta1/screener/stocks/most-actives.
type MostActivesResponse struct {
	LastUpdated time.Time    `json:"last_updated"`
	MostActives []MostActive `json:"most_actives"`
}

// MostActive is one ranked symbol. Volume and TradeCount are cumulative for the trading day.
type MostActive struct {
	Symbol     string `json:"symbol"`
	Volume     int64  `json:"volume"`
	TradeCount int64  `json:"trade_count"`
}
