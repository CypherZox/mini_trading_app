package bars

// barsResponse is the 200 body (contracts/bars.openapi.yaml, Bars). Times are Unix seconds.
type barsResponse struct {
	Symbol     string  `json:"symbol"`
	Period     *string `json:"period"` // null for an explicit window
	Resolution string  `json:"resolution"`
	From       int64   `json:"from"`
	To         int64   `json:"to"`
	HasMore    bool    `json:"hasMore"`
	Points     []point `json:"points"` // never nil, so it encodes as []
}

type point struct {
	Time       int64   `json:"time"`
	Open       float64 `json:"open"`
	High       float64 `json:"high"`
	Low        float64 `json:"low"`
	Close      float64 `json:"close"`
	Volume     float64 `json:"volume"`
	TradeCount int64   `json:"tradeCount"`
	VWAP       float64 `json:"vwap"`
}

func toBarsResponse(r Result) barsResponse {
	var period *string
	if r.Period != "" {
		p := string(r.Period)
		period = &p
	}
	points := make([]point, len(r.Bars))
	for i, b := range r.Bars {
		points[i] = point{
			Time: b.Time.Unix(), Open: b.Open, High: b.High, Low: b.Low, Close: b.Close,
			Volume: b.Volume, TradeCount: b.TradeCount, VWAP: b.VWAP,
		}
	}
	return barsResponse{
		Symbol: r.Symbol, Period: period, Resolution: string(r.Resolution),
		From: r.Window.From.Unix(), To: r.Window.To.Unix(), HasMore: r.HasMore, Points: points,
	}
}
