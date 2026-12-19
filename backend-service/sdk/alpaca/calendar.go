package alpaca

import (
	"context"
	"net/url"
	"time"
)

// Calendar returns the New York Stock Exchange's trading days from start to end (inclusive
// dates, as written in each time's own location). Closed days are absent.
func (c *client) Calendar(ctx context.Context, start, end time.Time) ([]CalendarDay, error) {
	q := url.Values{}
	q.Set("start", start.Format(time.DateOnly))
	q.Set("end", end.Format(time.DateOnly))
	q.Set("timezone", "UTC")
	var out struct {
		Calendar []CalendarDay `json:"calendar"`
	}
	if err := c.get(ctx, c.cfg.TradingURL, "/v3/calendar/XNYS", q, &out); err != nil {
		return nil, err
	}
	return out.Calendar, nil
}
