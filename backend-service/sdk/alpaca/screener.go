package alpaca

import (
	"context"
	"net/url"
	"strconv"
)

// MostActives ranks today's most active stocks. by is "volume" or "trades"; top is 1 to 100.
func (c *client) MostActives(ctx context.Context, by string, top int) (MostActivesResponse, error) {
	q := url.Values{}
	q.Set("by", by)
	q.Set("top", strconv.Itoa(top))

	var out MostActivesResponse
	if err := c.get(ctx, c.cfg.DataURL, "/v1beta1/screener/stocks/most-actives", q, &out); err != nil {
		return MostActivesResponse{}, err
	}
	return out, nil
}
