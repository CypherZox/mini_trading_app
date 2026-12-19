package alpaca

import (
	"errors"
	"time"
)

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

// Asset classes the app supports.
const (
	ClassUSEquity = "us_equity"
	ClassCrypto   = "crypto"
)

// ErrNotFound: Alpaca doesn't know the symbol.
var ErrNotFound = errors.New("alpaca: not found")

// Asset is one instrument as Alpaca knows it. Pass it back to StockBars or CryptoBars: it
// carries Alpaca's own symbol (BTC/USD for BTCUSD), which never leaves this package.
type Asset struct {
	Class    string // ClassUSEquity, ClassCrypto or another Alpaca class
	Exchange string
	Status   string // "active" or "inactive"

	dataSymbol string
}

// ErrPageLimit: a bars request had more pages than the client follows. The bars read so far
// are returned with it.
var ErrPageLimit = errors.New("alpaca: bars page limit reached")

// Bar is one bar as Alpaca sends it. T is the bar's start.
type Bar struct {
	T  time.Time `json:"t"`
	O  float64   `json:"o"`
	H  float64   `json:"h"`
	L  float64   `json:"l"`
	C  float64   `json:"c"`
	V  float64   `json:"v"` // fractional for crypto
	N  int64     `json:"n"`
	VW float64   `json:"vw"`
}

// CalendarDay is one trading day. Only Date, CoreStart and CoreEnd are always present; the
// pre-market start and after-hours end can be missing.
type CalendarDay struct {
	Date      string     `json:"date"` // YYYY-MM-DD
	PreStart  *time.Time `json:"pre_start"`
	CoreStart *time.Time `json:"core_start"`
	CoreEnd   *time.Time `json:"core_end"`
	PostEnd   *time.Time `json:"post_end"`
}
