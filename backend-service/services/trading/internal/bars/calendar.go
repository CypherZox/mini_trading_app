package bars

//go:generate go tool mockgen -source=calendar.go -destination=mocks/calendar_mock.go -package=mocks

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	"go.uber.org/zap"
)

// Calendar lifetimes and size (research R4).
const (
	pastMonthTTL    = 24 * time.Hour
	currentMonthTTL = time.Hour // today's session times can still change
	maxMonths       = 36
)

// Calendar gives the exchange's trading sessions. Internal only: never returned to clients.
type Calendar interface {
	// Sessions returns every session in the New York months that [from, to] touches, sorted.
	Sessions(ctx context.Context, from, to time.Time) ([]Session, error)
}

type calendar struct {
	client alpaca.Client
	log    *zap.Logger

	// mu is held across the upstream call: calendar misses are rare, and serialising them
	// means two requests never fetch the same month at once.
	mu     sync.Mutex
	months map[string]calendarMonth // key YYYY-MM
	order  []string                 // insertion order, oldest first
}

type calendarMonth struct {
	sessions []Session
	fetched  time.Time
}

func NewCalendar(client alpaca.Client, log *zap.Logger) Calendar {
	return &calendar{client: client, log: log, months: map[string]calendarMonth{}}
}

func (c *calendar) Sessions(ctx context.Context, from, to time.Time) ([]Session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	loc := newYork()
	first := monthStart(from.In(loc))
	last := monthStart(to.In(loc))
	var out []Session
	for m := first; !m.After(last); m = m.AddDate(0, 1, 0) {
		sessions, err := c.month(ctx, m)
		if err != nil {
			return nil, err
		}
		out = append(out, sessions...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}

// month returns one month's sessions, from the cache while fresh. start is the 1st, New York.
func (c *calendar) month(ctx context.Context, start time.Time) ([]Session, error) {
	key := start.Format("2006-01")
	now := time.Now()
	kept, ok := c.months[key]
	ttl := pastMonthTTL
	if !start.Before(monthStart(now.In(start.Location()))) {
		ttl = currentMonthTTL
	}
	if ok && now.Sub(kept.fetched) < ttl {
		return kept.sessions, nil
	}

	days, err := c.client.Calendar(ctx, start, start.AddDate(0, 1, -1))
	if err != nil {
		logUpstreamFailure(c.log, "calendar", err, ok, zap.String("month", key))
		if ok {
			return kept.sessions, nil
		}
		return nil, upstreamError(err)
	}

	sessions := make([]Session, 0, len(days))
	for _, d := range days {
		start, end := d.PreStart, d.PostEnd
		if start == nil {
			start = d.CoreStart
		}
		if end == nil {
			end = d.CoreEnd
		}
		if start == nil || end == nil {
			continue
		}
		sessions = append(sessions, Session{Date: d.Date, Start: *start, End: *end})
	}
	if !ok {
		c.order = append(c.order, key)
		if len(c.order) > maxMonths {
			delete(c.months, c.order[0])
			c.order = c.order[1:]
		}
	}
	c.months[key] = calendarMonth{sessions: sessions, fetched: now}
	return sessions, nil
}

// upstreamError turns an Alpaca failure into what the handler reports (research R8).
func upstreamError(err error) error {
	var apiErr *alpaca.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusTooManyRequests {
		return &BusyError{RetryAfter: apiErr.RetryAfter}
	}
	return ErrUnavailable
}

// logUpstreamFailure logs the status only: never a URL, query or key. A rejected key is an
// error; anything else a warning.
func logUpstreamFailure(log *zap.Logger, what string, err error, servingKept bool, fields ...zap.Field) {
	status := 0
	var apiErr *alpaca.APIError
	if errors.As(err, &apiErr) {
		status = apiErr.Status
	}
	fields = append(fields, zap.Int("status", status), zap.Bool("serving_kept_copy", servingKept))
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		log.Error("alpaca "+what+" request rejected", fields...)
		return
	}
	log.Warn("alpaca "+what+" request failed", fields...)
}
