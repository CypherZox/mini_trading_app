package bars

import (
	"sync"
	"time"
)

// newYork is the exchange's time zone. Loaded once; the binary embeds time/tzdata.
var newYork = sync.OnceValue(func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic("bars: America/New_York time zone missing: " + err.Error())
	}
	return loc
})

// Resolve turns a validated query into the window to fetch: it applies the period rules or
// moves an explicit stock window out of a closed period, rounds it to the bar grid, and checks
// the bar cap (research R3, R5). sessions must be sorted by Start and cover the window's
// neighbourhood; stocks need them, crypto and unknown instruments don't.
func Resolve(q Query, kind Kind, sessions []Session, now time.Time) (Window, error) {
	var (
		w   Window
		err error
	)
	if q.Period != "" {
		w, err = periodWindow(q.Period, kind, sessions, now)
	} else {
		w, err = explicitWindow(Window{From: q.From, To: q.To}, kind, sessions)
	}
	if err != nil {
		return Window{}, err
	}
	w = Round(w, q.Resolution, kind)
	if w.Bars(q.Resolution) > MaxBars {
		return Window{}, ErrWindowTooLarge
	}
	return w, nil
}

func periodWindow(p Period, kind Kind, sessions []Session, now time.Time) (Window, error) {
	switch {
	case p == Period1D && kind == Stock:
		return lastSessions(1, sessions, now)
	case p == Period1W && kind == Stock:
		return lastSessions(5, sessions, now)
	case p == Period1D:
		return Window{From: now.Add(-24 * time.Hour), To: now}, nil
	case p == Period1W:
		return Window{From: now.Add(-7 * 24 * time.Hour), To: now}, nil
	}
	months := map[Period]int{Period1M: 1, Period3M: 3, Period1Y: 12, Period5Y: 60}[p]
	// Calendar months on the exchange's calendar, so "1M" on 31 March starts on 3 March.
	return Window{From: now.In(newYork()).AddDate(0, -months, 0), To: now}, nil
}

// lastSessions spans the n latest sessions that have started by now, ending at now if the
// newest is still open.
func lastSessions(n int, sessions []Session, now time.Time) (Window, error) {
	started := 0
	for started < len(sessions) && !sessions[started].Start.After(now) {
		started++
	}
	if started < n {
		return Window{}, ErrUnavailable
	}
	newest, oldest := sessions[started-1], sessions[started-n]
	end := newest.End
	if now.Before(end) {
		end = now
	}
	return Window{From: oldest.Start, To: end}, nil
}

// explicitWindow moves a stock window lying entirely outside sessions back so it ends when the
// latest earlier session ends, keeping its length (FR-015). Other windows are kept.
func explicitWindow(w Window, kind Kind, sessions []Session) (Window, error) {
	if kind != Stock {
		return w, nil
	}
	var prev *Session
	for i := range sessions {
		s := &sessions[i]
		if s.Start.Before(w.To) && s.End.After(w.From) {
			return w, nil
		}
		if !s.End.After(w.To) {
			prev = s
		}
	}
	if prev == nil {
		return Window{}, ErrUnavailable
	}
	length := w.To.Sub(w.From)
	return Window{From: prev.End.Add(-length), To: prev.End}, nil
}

// Round widens w to whole bars: From down and To up, on the provider's bar grid (research R3).
// Stock days and weeks start at New York midnight (weeks on Monday); crypto ones at UTC
// midnight. Intraday bars are Unix-time multiples. The result is in UTC, with no monotonic
// clock reading, so equal windows compare equal with ==.
func Round(w Window, res Resolution, kind Kind) Window {
	loc := time.UTC
	if kind == Stock {
		loc = newYork()
	}
	down := func(t time.Time) time.Time { return floor(t, res, loc) }
	up := func(t time.Time) time.Time {
		if f := floor(t, res, loc); !f.Equal(t) {
			return next(f, res, loc)
		}
		return t
	}
	return Window{From: down(w.From).UTC(), To: up(w.To).UTC()}
}

func floor(t time.Time, res Resolution, loc *time.Location) time.Time {
	switch res {
	case Res1Day, Res1Week:
		y, m, d := t.In(loc).Date()
		day := time.Date(y, m, d, 0, 0, 0, 0, loc)
		if res == Res1Week {
			day = time.Date(y, m, d-(int(day.Weekday())+6)%7, 0, 0, 0, 0, loc)
		}
		return day
	}
	return t.Truncate(res.Duration())
}

func next(t time.Time, res Resolution, loc *time.Location) time.Time {
	switch res {
	case Res1Day, Res1Week:
		days := 1
		if res == Res1Week {
			days = 7
		}
		y, m, d := t.In(loc).Date()
		return time.Date(y, m, d+days, 0, 0, 0, 0, loc)
	}
	return t.Add(res.Duration())
}
