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

// Trade is one trade, from the stream ("t" messages) or a snapshot's latestTrade.
type Trade struct {
	ID         int64     `json:"i"`
	Exchange   string    `json:"x"`
	Price      float64   `json:"p"`
	Size       uint32    `json:"s"`
	Conditions []string  `json:"c"`
	Tape       string    `json:"z"`
	Timestamp  time.Time `json:"t"`
}

// Quote is one top-of-book quote. A price of 0 means that side has no active order.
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

// SnapshotsResponse is keyed by symbol. A symbol Alpaca has no stock data for is left out.
type SnapshotsResponse map[string]Snapshot

// Snapshot is one symbol's latest data. Each part can be missing.
type Snapshot struct {
	LatestTrade  *Trade `json:"latestTrade"`
	LatestQuote  *Quote `json:"latestQuote"`
	MinuteBar    *Bar   `json:"minuteBar"`
	DailyBar     *Bar   `json:"dailyBar"`
	PrevDailyBar *Bar   `json:"prevDailyBar"`
}

// Stream messages. Every frame Alpaca sends is a JSON array; each element is routed by T.

// StreamAuth is the first message after "connected". It carries the keys: never log it.
type StreamAuth struct {
	Action string `json:"action"` // "auth"
	Key    string `json:"key"`
	Secret string `json:"secret"`
}

// StreamSubscribe changes subscriptions; Action is "subscribe" or "unsubscribe". Every list
// is omitted when empty, so a prices request carries only trades and quotes, and a bars
// request only the three bar channels.
type StreamSubscribe struct {
	Action      string   `json:"action"`
	Trades      []string `json:"trades,omitempty"`
	Quotes      []string `json:"quotes,omitempty"`
	Bars        []string `json:"bars,omitempty"`
	UpdatedBars []string `json:"updatedBars,omitempty"`
	DailyBars   []string `json:"dailyBars,omitempty"`
}

// StreamControl is a "success" or "error" element. Code is set on errors only.
type StreamControl struct {
	T    string `json:"T"`
	Msg  string `json:"msg,omitempty"`
	Code int    `json:"code,omitempty"`
}

// StreamSubscription is the full subscription list, sent after every (un)subscribe.
type StreamSubscription struct {
	T           string   `json:"T"` // "subscription"
	Trades      []string `json:"trades"`
	Quotes      []string `json:"quotes"`
	Bars        []string `json:"bars"`
	UpdatedBars []string `json:"updatedBars"`
	DailyBars   []string `json:"dailyBars"`
}

// StreamTrade is a "t" element.
type StreamTrade struct {
	T      string `json:"T"`
	Symbol string `json:"S"`
	Trade
}

// StreamQuote is a "q" element.
type StreamQuote struct {
	T      string `json:"T"`
	Symbol string `json:"S"`
	Quote
}

// StreamBar is a "b" (minute), "u" (corrected minute) or "d" (running daily) element. Its
// fields are those of a REST bar; v and n are whole numbers for stocks.
type StreamBar struct {
	T      string `json:"T"`
	Symbol string `json:"S"`
	Bar
}
