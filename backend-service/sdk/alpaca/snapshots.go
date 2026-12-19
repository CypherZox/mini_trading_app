package alpaca

import (
	"context"
	"net/url"
	"strings"
)

// Snapshots returns the latest trade, quote and daily bars for US stocks on the IEX feed, in
// one call. A symbol Alpaca has no stock data for (unknown, crypto) is absent from the map.
func (c *client) Snapshots(ctx context.Context, symbols []string) (SnapshotsResponse, error) {
	q := url.Values{}
	q.Set("symbols", strings.Join(symbols, ","))
	q.Set("feed", "iex")
	var out SnapshotsResponse
	if err := c.get(ctx, c.cfg.DataURL, "/v2/stocks/snapshots", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}
