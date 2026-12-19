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
	// Cheaper than asking Alpaca whether anything is older: the app stops after one empty page
	// (plan, FR-021 deviation).
	result.HasMore = len(points) > 0
	result.Bars = points
	return result, nil
}
