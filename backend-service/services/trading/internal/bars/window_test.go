package bars_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/bars"
)

// fixtureSessions reads the recorded v3 calendar (2026-11-01 to 2027-01-31).
func fixtureSessions(t *testing.T) []bars.Session {
	t.Helper()
	raw, err := os.ReadFile("testdata/calendar_v3.json")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Calendar []struct {
			Date     string    `json:"date"`
			PreStart time.Time `json:"pre_start"`
			PostEnd  time.Time `json:"post_end"`
		} `json:"calendar"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	out := make([]bars.Session, len(body.Calendar))
	for i, d := range body.Calendar {
		out[i] = bars.Session{Date: d.Date, Start: d.PreStart, End: d.PostEnd}
	}
	return out
}

func ny(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func utc(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, time.UTC)
}

type resolveCase struct {
	name     string
	q        bars.Query
	kind     bars.Kind
	now      time.Time
	from, to time.Time
	wantErr  error
}

func runResolve(t *testing.T, cases []resolveCase) {
	t.Helper()
	sessions := fixtureSessions(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, err := bars.Resolve(c.q, c.kind, sessions, c.now)

			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("err = %v, want %v", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !w.From.Equal(c.from) || !w.To.Equal(c.to) {
				t.Errorf("window = [%s, %s), want [%s, %s)",
					w.From.UTC().Format(time.RFC3339), w.To.UTC().Format(time.RFC3339),
					c.from.UTC().Format(time.RFC3339), c.to.UTC().Format(time.RFC3339))
			}
		})
	}
}

func period(p bars.Period) bars.Query {
	return bars.Query{Symbol: "X", Period: p, Resolution: p.Resolution()}
}

// FR-010 to FR-014, SC-003, research R3 and R5. Sessions in winter run 09:00Z to 01:00Z.
func TestResolve_Periods(t *testing.T) {
	loc := ny(t)
	at := func(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, loc) }
	runResolve(t, []resolveCase{
		// Stock 1D: the latest session that has started, up to now (rounded up to 5 min).
		{"1D pre-market", period(bars.Period1D), bars.Stock, at(2026, 12, 16, 5, 2),
			utc(2026, 12, 16, 9, 0), utc(2026, 12, 16, 10, 5), nil},
		{"1D core hours", period(bars.Period1D), bars.Stock, at(2026, 12, 16, 11, 0),
			utc(2026, 12, 16, 9, 0), utc(2026, 12, 16, 16, 0), nil},
		{"1D after hours", period(bars.Period1D), bars.Stock, at(2026, 12, 16, 18, 31),
			utc(2026, 12, 16, 9, 0), utc(2026, 12, 16, 23, 35), nil},
		{"1D before pre-market is yesterday", period(bars.Period1D), bars.Stock, at(2026, 12, 15, 2, 0),
			utc(2026, 12, 14, 9, 0), utc(2026, 12, 15, 1, 0), nil},
		{"1D Saturday is Friday", period(bars.Period1D), bars.Stock, at(2026, 12, 19, 12, 0),
			utc(2026, 12, 18, 9, 0), utc(2026, 12, 19, 1, 0), nil},
		{"1D after a Monday holiday is Friday", period(bars.Period1D), bars.Stock, at(2027, 1, 19, 2, 0),
			utc(2027, 1, 15, 9, 0), utc(2027, 1, 16, 1, 0), nil},
		{"1D early close ends at 17:00", period(bars.Period1D), bars.Stock, at(2026, 11, 27, 19, 0),
			utc(2026, 11, 27, 9, 0), utc(2026, 11, 27, 22, 0), nil},
		{"1D on Thanksgiving is the day before", period(bars.Period1D), bars.Stock, at(2026, 11, 26, 12, 0),
			utc(2026, 11, 25, 9, 0), utc(2026, 11, 26, 1, 0), nil},

		// Stock 1W: the five latest sessions that have started.
		{"1W across a weekend", period(bars.Period1W), bars.Stock, at(2026, 12, 15, 12, 0),
			utc(2026, 12, 9, 9, 0), utc(2026, 12, 15, 17, 0), nil},
		{"1W across Thanksgiving", period(bars.Period1W), bars.Stock, at(2026, 11, 30, 12, 10),
			utc(2026, 11, 23, 9, 0), utc(2026, 11, 30, 17, 30), nil},

		// Trailing periods: calendar months back from now, rounded to the bar grid.
		{"1M", period(bars.Period1M), bars.Stock, at(2026, 12, 18, 10, 2),
			utc(2026, 11, 18, 15, 0), utc(2026, 12, 18, 16, 0), nil},
		{"3M crosses DST, days at New York midnight", period(bars.Period3M), bars.Stock, at(2026, 12, 18, 10, 2),
			utc(2026, 9, 18, 4, 0), utc(2026, 12, 19, 5, 0), nil},
		{"1Y", period(bars.Period1Y), bars.Stock, at(2026, 12, 18, 10, 2),
			utc(2025, 12, 18, 5, 0), utc(2026, 12, 19, 5, 0), nil},
		{"5Y, weeks from Monday New York midnight", period(bars.Period5Y), bars.Stock, at(2026, 12, 18, 10, 2),
			utc(2021, 12, 13, 5, 0), utc(2026, 12, 21, 5, 0), nil},

		// Crypto: trailing, days and weeks on UTC midnight.
		{"crypto 1D", period(bars.Period1D), bars.Crypto, at(2026, 12, 19, 10, 2),
			utc(2026, 12, 18, 15, 0), utc(2026, 12, 19, 15, 5), nil},
		{"crypto 1W", period(bars.Period1W), bars.Crypto, at(2026, 12, 19, 10, 2),
			utc(2026, 12, 12, 15, 0), utc(2026, 12, 19, 15, 30), nil},
		{"crypto 1Y on UTC midnight", period(bars.Period1Y), bars.Crypto, at(2026, 12, 18, 10, 2),
			utc(2025, 12, 18, 0, 0), utc(2026, 12, 19, 0, 0), nil},
		{"crypto 5Y on Monday UTC", period(bars.Period5Y), bars.Crypto, at(2026, 12, 18, 10, 2),
			utc(2021, 12, 13, 0, 0), utc(2026, 12, 21, 0, 0), nil},
		{"unknown uses crypto rules", period(bars.Period1D), bars.Unknown, at(2026, 12, 19, 10, 2),
			utc(2026, 12, 18, 15, 0), utc(2026, 12, 19, 15, 5), nil},
	})
}

// Research R3: day rounding follows the New York calendar day, which is 25 hours long on
// 2026-11-01 (DST ends).
func TestRound_StockDayOnDSTChange(t *testing.T) {
	loc := ny(t)
	w := bars.Window{From: time.Date(2026, 11, 1, 10, 0, 0, 0, loc), To: time.Date(2026, 11, 1, 10, 0, 1, 0, loc)}

	got := bars.Round(w, bars.Res1Day, bars.Stock)

	if !got.From.Equal(utc(2026, 11, 1, 4, 0)) || !got.To.Equal(utc(2026, 11, 2, 5, 0)) {
		t.Errorf("Round = [%s, %s), want [04:00Z, next day 05:00Z)", got.From.UTC(), got.To.UTC())
	}
}

// FR-017: every period fits the bar cap, at any time in the fixture.
func TestResolve_EveryPeriodFitsTheCap(t *testing.T) {
	sessions := fixtureSessions(t)
	for _, now := range []time.Time{utc(2026, 11, 27, 23, 0), utc(2026, 12, 28, 14, 0), utc(2027, 1, 19, 7, 0)} {
		for _, p := range []bars.Period{bars.Period1D, bars.Period1W, bars.Period1M, bars.Period3M, bars.Period1Y, bars.Period5Y} {
			for _, k := range []bars.Kind{bars.Stock, bars.Crypto} {
				w, err := bars.Resolve(period(p), k, sessions, now)
				if err != nil || w.Bars(p.Resolution()) > bars.MaxBars {
					t.Errorf("%s %v at %s: %d bars, err %v", p, k, now, w.Bars(p.Resolution()), err)
				}
			}
		}
	}
}

func explicit(res bars.Resolution, from, to time.Time) bars.Query {
	return bars.Query{Symbol: "X", Resolution: res, From: from, To: to}
}

// FR-015, FR-017, US2 scenarios 2, 3 and 5.
func TestResolve_ExplicitWindows(t *testing.T) {
	now := utc(2026, 12, 21, 15, 0) // a Monday
	base := utc(2026, 12, 21, 12, 0)
	runResolve(t, []resolveCase{
		{"weekday window is only rounded", explicit(bars.Res5Min, utc(2026, 12, 16, 14, 2), utc(2026, 12, 16, 15, 58)), bars.Stock, now,
			utc(2026, 12, 16, 14, 0), utc(2026, 12, 16, 16, 0), nil},
		{"partly in a session is kept", explicit(bars.Res1Hour, utc(2026, 12, 18, 22, 0), utc(2026, 12, 19, 12, 0)), bars.Stock, now,
			utc(2026, 12, 18, 22, 0), utc(2026, 12, 19, 12, 0), nil},
		{"weekend moves to end at Friday's close, same length", explicit(bars.Res1Hour, utc(2026, 12, 19, 12, 0), utc(2026, 12, 20, 12, 0)), bars.Stock, now,
			utc(2026, 12, 18, 1, 0), utc(2026, 12, 19, 1, 0), nil},
		{"Thanksgiving moves to the day before", explicit(bars.Res1Hour, utc(2026, 11, 26, 12, 0), utc(2026, 11, 26, 20, 0)), bars.Stock, now,
			utc(2026, 11, 25, 17, 0), utc(2026, 11, 26, 1, 0), nil},
		{"overnight gap moves to the evening before", explicit(bars.Res5Min, utc(2026, 12, 17, 3, 0), utc(2026, 12, 17, 5, 0)), bars.Stock, now,
			utc(2026, 12, 16, 23, 0), utc(2026, 12, 17, 1, 0), nil},
		{"crypto weekend is never moved", explicit(bars.Res1Hour, utc(2026, 12, 19, 12, 0), utc(2026, 12, 20, 12, 0)), bars.Crypto, now,
			utc(2026, 12, 19, 12, 0), utc(2026, 12, 20, 12, 0), nil},

		{"exactly 2,000 bars", explicit(bars.Res5Min, base.Add(-2000*5*time.Minute), base), bars.Crypto, now,
			base.Add(-2000 * 5 * time.Minute), base, nil},
		{"2,001 bars", explicit(bars.Res5Min, base.Add(-2001*5*time.Minute), base), bars.Crypto, now,
			time.Time{}, time.Time{}, bars.ErrWindowTooLarge},
		{"rounding pushes it over", explicit(bars.Res5Min, base.Add(-2000*5*time.Minute-time.Second), base), bars.Crypto, now,
			time.Time{}, time.Time{}, bars.ErrWindowTooLarge},
	})
}

// Feature 006 FR-041: one-minute windows round to the minute and are capped at 2,000 bars.
func TestResolve_OneMinuteWindows(t *testing.T) {
	now := utc(2026, 12, 21, 15, 0)
	base := utc(2026, 12, 21, 12, 0)
	sec := func(t time.Time, s int) time.Time { return t.Add(time.Duration(s) * time.Second) }
	runResolve(t, []resolveCase{
		{"rounded to the minute", explicit(bars.Res1Min, sec(utc(2026, 12, 16, 14, 2), 30), sec(utc(2026, 12, 16, 15, 58), 10)), bars.Stock, now,
			utc(2026, 12, 16, 14, 2), utc(2026, 12, 16, 15, 59), nil},
		{"exactly 2,000 minutes", explicit(bars.Res1Min, base.Add(-2000*time.Minute), base), bars.Crypto, now,
			base.Add(-2000 * time.Minute), base, nil},
		{"2,001 minutes", explicit(bars.Res1Min, base.Add(-2001*time.Minute), base), bars.Crypto, now,
			time.Time{}, time.Time{}, bars.ErrWindowTooLarge},
	})
}
