package alpaca

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// maxPages bounds one bars request. With the backend's 2,000-bar cap and limit=10000, one page
// is the normal case; the cap only guards against a misbehaving token loop.
const maxPages = 10

const pageLimit = 10000

// StockBars returns split-adjusted IEX bars for a US stock, oldest first. end is inclusive, as
// Alpaca treats it; the caller trims to its own window. ErrPageLimit comes with the bars read
// when more than maxPages pages exist.
func (c *client) StockBars(ctx context.Context, a Asset, timeframe string, start, end time.Time) ([]Bar, error) {
	return c.bars(ctx, a, barsQuery(a, timeframe, start, end), 0)
}

// CryptoBars uses the provider's pair symbol with the same inclusive bounds as stocks.
func (c *client) CryptoBars(ctx context.Context, a Asset, timeframe string, start, end time.Time) ([]Bar, error) {
	return c.bars(ctx, a, barsQuery(a, timeframe, start, end), 0)
}

// BarsBefore uses an explicit lower bound because an omitted start defaults to today.
// Provider timestamps for every supported candle are whole seconds and end is inclusive.
func (c *client) BarsBefore(ctx context.Context, a Asset, timeframe string, before time.Time, limit int) ([]Bar, error) {
	q := barsQuery(a, timeframe, time.Unix(0, 0), before.Add(-time.Second))
	q.Set("sort", "desc")
	q.Set("limit", strconv.Itoa(limit))
	return c.bars(ctx, a, q, limit)
}

func barsQuery(a Asset, timeframe string, start, end time.Time) url.Values {
	q := url.Values{}
	q.Set("symbols", a.dataSymbol)
	q.Set("timeframe", timeframe)
	q.Set("start", start.UTC().Format(time.RFC3339))
	q.Set("end", end.UTC().Format(time.RFC3339))
	q.Set("limit", strconv.Itoa(pageLimit))
	q.Set("sort", "asc")
	return q
}

func (c *client) bars(ctx context.Context, a Asset, q url.Values, limit int) ([]Bar, error) {
	path := "/v1beta3/crypto/us/bars"
	if a.Class == ClassUSEquity {
		path = "/v2/stocks/bars"
		q.Set("feed", "iex")
		q.Set("adjustment", "split")
	}
	var all []Bar
	for range maxPages {
		var page struct {
			Bars          map[string][]Bar `json:"bars"`
			NextPageToken *string          `json:"next_page_token"`
		}
		if err := c.get(ctx, c.cfg.DataURL, path, q, &page); err != nil {
			return nil, err
		}
		// A symbol with no trades in the window has no key at all.
		all = append(all, page.Bars[a.dataSymbol]...)
		if limit > 0 && len(all) >= limit {
			return all[:limit], nil
		}
		if page.NextPageToken == nil || *page.NextPageToken == "" {
			return all, nil
		}
		q.Set("page_token", *page.NextPageToken)
	}
	return all, ErrPageLimit
}
