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
	q := barsQuery(a, timeframe, start, end)
	q.Set("feed", "iex")
	q.Set("adjustment", "split")
	return c.bars(ctx, "/v2/stocks/bars", a.dataSymbol, q)
}

// CryptoBars returns bars for a crypto pair, oldest first, with the same end and paging rules
// as StockBars.
func (c *client) CryptoBars(ctx context.Context, a Asset, timeframe string, start, end time.Time) ([]Bar, error) {
	return c.bars(ctx, "/v1beta3/crypto/us/bars", a.dataSymbol, barsQuery(a, timeframe, start, end))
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

func (c *client) bars(ctx context.Context, path, symbol string, q url.Values) ([]Bar, error) {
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
		all = append(all, page.Bars[symbol]...)
		if page.NextPageToken == nil || *page.NextPageToken == "" {
			return all, nil
		}
		q.Set("page_token", *page.NextPageToken)
	}
	return all, ErrPageLimit
}
