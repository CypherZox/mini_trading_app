// Package bars serves an instrument's price history for the detail-screen chart (feature 005).
package bars

import (
	"errors"
	"fmt"
	"time"
)

// MaxBars is the most bars one window may hold (FR-017). It keeps every request to one cheap
// upstream call.
const MaxBars = 2000

// Resolution is the length of each bar. Its value is also Alpaca's timeframe spelling.
type Resolution string

const (
	// Res1Min is for explicit windows only: no period uses it (feature 006 FR-040).
	Res1Min  Resolution = "1Min"
	Res5Min  Resolution = "5Min"
	Res30Min Resolution = "30Min"
	Res1Hour Resolution = "1Hour"
	Res1Day  Resolution = "1Day"
	Res1Week Resolution = "1Week"
)

// Duration is the bar length, or 0 for a resolution not accepted (FR-004). Day and week are
// nominal lengths for the bar-count check; rounding uses calendar days and weeks.
func (r Resolution) Duration() time.Duration {
	switch r {
	case Res1Min:
		return time.Minute
	case Res5Min:
		return 5 * time.Minute
	case Res30Min:
		return 30 * time.Minute
	case Res1Hour:
		return time.Hour
	case Res1Day:
		return 24 * time.Hour
	case Res1Week:
		return 7 * 24 * time.Hour
	}
	return 0
}

// Period is a named chart view with a fixed resolution (FR-010).
type Period string

const (
	Period1D Period = "1D"
	Period1W Period = "1W"
	Period1M Period = "1M"
	Period3M Period = "3M"
	Period1Y Period = "1Y"
	Period5Y Period = "5Y"
)

// Resolution is the period's bar size, or "" for an unknown period.
func (p Period) Resolution() Resolution {
	switch p {
	case Period1D:
		return Res5Min
	case Period1W:
		return Res30Min
	case Period1M:
		return Res1Hour
	case Period3M, Period1Y:
		return Res1Day
	case Period5Y:
		return Res1Week
	}
	return ""
}

// Kind is what the server decided an instrument is, from its asset class.
type Kind int

const (
	Unknown Kind = iota
	Stock
	Crypto
)

// Query is a validated request: a period, an explicit window, or an exclusive cursor.
type Query struct {
	Symbol     string
	Period     Period
	Resolution Resolution
	From, To   time.Time // explicit windows only
	Before     time.Time // cursor requests only
}

// Window is [From, To).
type Window struct {
	From, To time.Time
}

// Bars is how many bars of res the window can hold, rounded up.
func (w Window) Bars(res Resolution) int {
	d := res.Duration()
	return int((w.To.Sub(w.From) + d - 1) / d)
}

// Session is one trading day, from the pre-market start to the after-hours end. Internal only.
type Session struct {
	Date       string // YYYY-MM-DD, New York
	Start, End time.Time
}

// Bar is one interval of trading. Time is its start.
type Bar struct {
	Time       time.Time
	Open       float64
	High       float64
	Low        float64
	Close      float64
	Volume     float64
	TradeCount int64
	VWAP       float64
}

// Result is what the service answers with.
type Result struct {
	Symbol     string
	Period     Period // "" for an explicit window
	Resolution Resolution
	Window     Window
	HasMore    bool
	Bars       []Bar
}

var (
	ErrInvalidQuery      = errors.New("choose one period, window or cursor")
	ErrInvalidPeriod     = errors.New("invalid period")
	ErrInvalidResolution = errors.New("invalid resolution")
	ErrInvalidWindow     = errors.New("invalid window")
	ErrWindowTooLarge    = errors.New("window too large")
	// ErrUnavailable: market data failed and nothing is kept for this request.
	ErrUnavailable = errors.New("market data unavailable")
)

// BusyError: market data is rate limiting us and nothing is kept for this request.
type BusyError struct {
	RetryAfter time.Duration // 0 when the provider didn't say
}

func (e *BusyError) Error() string {
	return fmt.Sprintf("market data busy (retry after %s)", e.RetryAfter)
}
