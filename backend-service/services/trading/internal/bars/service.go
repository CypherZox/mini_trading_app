package bars

//go:generate go tool mockgen -source=service.go -destination=mocks/service_mock.go -package=mocks

import (
	"context"
	"net/url"
	"time"
)

// Service answers a bars request: it validates it, decides the window and reads the bars.
type Service interface {
	// Bars takes the symbol from the path and the raw query string values. Validation errors
	// are the Err* values in model.go; Alpaca failures are ErrUnavailable or *BusyError.
	Bars(ctx context.Context, symbol string, q url.Values) (Result, error)
}

type service struct {
	repo Repository
	cal  Calendar
}

func NewService(repo Repository, cal Calendar) Service {
	return &service{repo: repo, cal: cal}
}

func (s *service) Bars(ctx context.Context, symbol string, values url.Values) (Result, error) {
	now := time.Now()
	q, err := ParseQuery(symbol, values, now)
	if err != nil {
		return Result{}, err
	}
	kind, err := s.repo.Kind(ctx, q.Symbol)
	if err != nil {
		return Result{}, err
	}

	if !q.Before.IsZero() {
		return s.olderPage(ctx, q, kind)
	}

	var sessions []Session
	if kind == Stock {
		// Every rule needs at most the month of the window's end and the one before it.
		end := now.UTC()
		if q.Period == "" {
			end = q.To.UTC()
		}
		if sessions, err = s.cal.Sessions(ctx, end.AddDate(0, -1, 0), end); err != nil {
			return Result{}, err
		}
	}
	w, err := Resolve(q, kind, sessions, now)
	if err != nil {
		return Result{}, err
	}
	result := Result{Symbol: q.Symbol, Period: q.Period, Resolution: q.Resolution, Window: w}
	if kind == Unknown {
		return result, nil // nothing to chart; not an error (FR-024)
	}
	points, err := s.repo.Bars(ctx, q.Symbol, kind, q.Resolution, w)
	if err != nil {
		return Result{}, err
	}
	// Fixed windows supply candle constituents. Only the chart period needs a cursor probe.
	if q.Period != "" {
		earlier, err := s.repo.Before(ctx, q.Symbol, kind, q.Resolution, w.From)
		if err != nil {
			return Result{}, err
		}
		result.HasMore = len(earlier) > 0
	} else {
		result.HasMore = len(points) > 0
	}
	result.Bars = points
	return result, nil
}

const historyPageSize = 200

func (s *service) olderPage(ctx context.Context, q Query, kind Kind) (Result, error) {
	// Keep a valid half-open interval even if the cursor has exhausted the feed.
	result := Result{Symbol: q.Symbol, Resolution: q.Resolution, Window: Window{From: time.Unix(0, 0).UTC(), To: q.Before}}
	if kind == Unknown {
		return result, nil
	}
	points, err := s.repo.Before(ctx, q.Symbol, kind, q.Resolution, q.Before)
	if err != nil {
		return Result{}, err
	}
	// The oldest extra candle belongs to the next request. Never mutate the cached slice.
	if len(points) > historyPageSize {
		result.HasMore = true
		points = points[len(points)-historyPageSize:]
	}
	if len(points) > 0 {
		result.Window.From = points[0].Time
	}
	result.Bars = points
	return result, nil
}
