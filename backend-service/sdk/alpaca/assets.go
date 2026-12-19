package alpaca

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

// Asset looks a symbol up on the trading host. It takes our form (BTCUSD, BRK.B) and returns
// ErrNotFound when Alpaca doesn't know it.
func (c *client) Asset(ctx context.Context, symbol string) (Asset, error) {
	var out struct {
		Symbol   string `json:"symbol"`
		Class    string `json:"class"`
		Exchange string `json:"exchange"`
		Status   string `json:"status"`
	}
	err := c.get(ctx, c.cfg.TradingURL, "/v2/assets/"+url.PathEscape(symbol), url.Values{}, &out)
	if apiErr := (*APIError)(nil); errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return Asset{}, ErrNotFound
	}
	if err != nil {
		return Asset{}, err
	}
	return Asset{Class: out.Class, Exchange: out.Exchange, Status: out.Status, dataSymbol: out.Symbol}, nil
}
