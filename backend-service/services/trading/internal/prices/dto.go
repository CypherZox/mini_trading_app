package prices

import (
	"encoding/json"
	"time"
)

// Client → server.
type clientMessage struct {
	Type    string   `json:"type"`
	Token   string   `json:"token"`
	Symbols []string `json:"symbols"`
	// Channels is kept raw so a value that isn't a list of strings is a bad_request rather
	// than a decoding failure of the whole message (feature 006 research R8). Absent: prices.
	Channels json.RawMessage `json:"channels"`
}

// Server → client. One struct per message type, so each carries exactly the contract's fields.

type typeMessage struct {
	Type string `json:"type"` // "ready"
}

type quotesMessage struct {
	Type string     `json:"type"` // "snapshot" | "quotes"
	Data []quoteDTO `json:"data"`
}

type statusMessage struct {
	Type     string `json:"type"` // "status"
	Upstream Status `json:"upstream"`
}

type symbolsMessage struct {
	Type    string   `json:"type"` // "unavailable"
	Symbols []string `json:"symbols"`
}

type errorMessage struct {
	Type    string   `json:"type"` // "error"
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Symbols []string `json:"symbols,omitempty"`
	Channel string   `json:"channel,omitempty"` // "quotes" or "bars" on a symbol_limit; absent otherwise
}

type barsMessage struct {
	Type string   `json:"type"` // "bars"
	Data []barDTO `json:"data"`
}

// barDTO is the contract's Bar. Times are Unix seconds, like the history endpoint's points.
type barDTO struct {
	Symbol     string  `json:"symbol"`
	Kind       BarKind `json:"kind"`
	Time       int64   `json:"time"`
	Open       float64 `json:"open"`
	High       float64 `json:"high"`
	Low        float64 `json:"low"`
	Close      float64 `json:"close"`
	Volume     int64   `json:"volume"`
	TradeCount int64   `json:"tradeCount"`
	VWAP       float64 `json:"vwap"`
	Revised    bool    `json:"revised"`
}

func toBarDTOs(bars []Bar) []barDTO {
	out := make([]barDTO, 0, len(bars))
	for _, b := range bars {
		out = append(out, barDTO{
			Symbol: b.Symbol, Kind: b.Kind, Time: b.Time.Unix(),
			Open: b.Open, High: b.High, Low: b.Low, Close: b.Close,
			Volume: b.Volume, TradeCount: b.TradeCount, VWAP: b.VWAP, Revised: b.Revised,
		})
	}
	return out
}

type quoteDTO struct {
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

func toQuoteDTOs(quotes []Quote, sentAt time.Time) []quoteDTO {
	out := make([]quoteDTO, 0, len(quotes))
	for _, q := range quotes {
		out = append(out, quoteDTO{
			Symbol:        q.Symbol,
			Price:         q.Price,
			Basis:         q.Basis,
			Bid:           q.Bid,
			Ask:           q.Ask,
			PreviousClose: q.PreviousClose,
			AsOf:          q.AsOf.UnixMilli(),
			SentAt:        sentAt.UnixMilli(),
			Source:        q.Source,
		})
	}
	return out
}

// Error codes clients branch on.
const (
	codeBadRequest    = "bad_request"
	codeInvalidSymbol = "invalid_symbol"
	codeSymbolLimit   = "symbol_limit"
	codeUnauthorized  = "unauthorized"
	codeTokenExpired  = "token_expired"
)

// errorText is the human sentence for each code. It never carries internal details.
func errorText(code string) string {
	switch code {
	case codeBadRequest:
		return "That message isn't valid."
	case codeInvalidSymbol:
		return "Some symbols aren't valid."
	case codeSymbolLimit:
		return "Too many symbols are streaming right now. Try again later."
	case codeUnauthorized:
		return "Sign in to stream prices."
	case codeTokenExpired:
		return "Sign in again."
	}
	return "Something went wrong."
}
