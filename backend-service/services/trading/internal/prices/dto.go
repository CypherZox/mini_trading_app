package prices

import "time"

// Client → server.
type clientMessage struct {
	Type    string   `json:"type"`
	Token   string   `json:"token"`
	Symbols []string `json:"symbols"`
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
