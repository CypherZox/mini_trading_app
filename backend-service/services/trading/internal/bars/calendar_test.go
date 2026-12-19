package bars_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	alpacamocks "github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca/mocks"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/bars"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// A synctest bubble starts at 2000-01-01 00:00 UTC, which is 1999-12-31 19:00 in New York: the
// current exchange month is December 1999 and November 1999 is in the past.

func newCalendar(t *testing.T) (bars.Calendar, *alpacamocks.MockClient) {
	t.Helper()
	client := alpacamocks.NewMockClient(gomock.NewController(t))
	return bars.NewCalendar(client, zap.NewNop()), client
}

func ptr(t time.Time) *time.Time { return &t }

// calMonth is one New York calendar month, as the [first, last] day arguments of a call.
type calMonth struct{ first, last string }

func month(first, last string) calMonth { return calMonth{first, last} }

// expect sets up one Calendar call for m.
func expect(client *alpacamocks.MockClient, m calMonth) *gomock.Call {
	date := func(want string) gomock.Matcher {
		return gomock.Cond(func(x any) bool { return x.(time.Time).Format(time.DateOnly) == want })
	}
	return client.EXPECT().Calendar(gomock.Any(), date(m.first), date(m.last))
}

func day(date string, pre, coreStart, coreEnd, post time.Time) alpaca.CalendarDay {
	d := alpaca.CalendarDay{Date: date, CoreStart: &coreStart, CoreEnd: &coreEnd}
	if !pre.IsZero() {
		d.PreStart = ptr(pre)
	}
	if !post.IsZero() {
		d.PostEnd = ptr(post)
	}
	return d
}

var (
	nov30 = day("1999-11-30", utc(1999, 11, 30, 9, 0), utc(1999, 11, 30, 14, 30), utc(1999, 11, 30, 21, 0), utc(1999, 12, 1, 1, 0))
	dec01 = day("1999-12-01", utc(1999, 12, 1, 9, 0), utc(1999, 12, 1, 14, 30), utc(1999, 12, 1, 21, 0), utc(1999, 12, 2, 1, 0))
	// No pre-market or after-hours times: the core session stands in.
	dec02 = day("1999-12-02", time.Time{}, utc(1999, 12, 2, 14, 30), utc(1999, 12, 2, 21, 0), time.Time{})
)

func sessions(t *testing.T, cal bars.Calendar, from, to time.Time) []bars.Session {
	t.Helper()
	got, err := cal.Sessions(context.Background(), from, to)
	if err != nil {
		t.Fatalf("Sessions: %v", err)
	}
	return got
}

// Research R4: one call per month touched, sessions sorted, pre/post with a core fallback.
func TestCalendar_FetchesEachMonthOnceAndMaps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cal, client := newCalendar(t)
		expect(client, month("1999-11-01", "1999-11-30")).Return([]alpaca.CalendarDay{nov30}, nil)
		expect(client, month("1999-12-01", "1999-12-31")).Return([]alpaca.CalendarDay{dec01, dec02}, nil)

		got := sessions(t, cal, utc(1999, 11, 29, 12, 0), utc(1999, 12, 3, 0, 0))
		again := sessions(t, cal, utc(1999, 11, 29, 12, 0), utc(1999, 12, 3, 0, 0))

		want := []bars.Session{
			{Date: "1999-11-30", Start: utc(1999, 11, 30, 9, 0), End: utc(1999, 12, 1, 1, 0)},
			{Date: "1999-12-01", Start: utc(1999, 12, 1, 9, 0), End: utc(1999, 12, 2, 1, 0)},
			{Date: "1999-12-02", Start: utc(1999, 12, 2, 14, 30), End: utc(1999, 12, 2, 21, 0)},
		}
		for _, list := range [][]bars.Session{got, again} {
			if len(list) != len(want) {
				t.Fatalf("sessions = %+v, want %+v", list, want)
			}
			for i := range want {
				if list[i].Date != want[i].Date || !list[i].Start.Equal(want[i].Start) || !list[i].End.Equal(want[i].End) {
					t.Errorf("session %d = %+v, want %+v", i, list[i], want[i])
				}
			}
		}
	})
}

// Research R4: a past month is kept 24 hours.
func TestCalendar_PastMonthKeptOneDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cal, client := newCalendar(t)
		nov := month("1999-11-01", "1999-11-30")
		from, to := utc(1999, 11, 10, 0, 0), utc(1999, 11, 11, 0, 0)

		expect(client, nov).Return([]alpaca.CalendarDay{nov30}, nil)
		sessions(t, cal, from, to)
		time.Sleep(24*time.Hour - time.Second)
		sessions(t, cal, from, to) // still kept

		time.Sleep(2 * time.Second)
		expect(client, nov).Return([]alpaca.CalendarDay{nov30}, nil)
		sessions(t, cal, from, to)
	})
}

// Research R4: the current month is kept 1 hour, since today's session times can change.
func TestCalendar_CurrentMonthKeptOneHour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cal, client := newCalendar(t)
		dec := month("1999-12-01", "1999-12-31")
		from, to := utc(1999, 12, 30, 0, 0), utc(1999, 12, 31, 0, 0)

		expect(client, dec).Return([]alpaca.CalendarDay{dec01}, nil)
		sessions(t, cal, from, to)
		time.Sleep(59 * time.Minute)
		sessions(t, cal, from, to)

		time.Sleep(2 * time.Minute)
		expect(client, dec).Return([]alpaca.CalendarDay{dec01}, nil)
		sessions(t, cal, from, to)
	})
}

// Research R4: at most 36 months are kept; the oldest kept goes first.
func TestCalendar_KeepsAtMost36Months(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cal, client := newCalendar(t)
		client.EXPECT().Calendar(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil).Times(37)
		start := time.Date(1996, 11, 15, 12, 0, 0, 0, time.UTC)
		for i := range 37 { // November 1996 to November 1999
			m := start.AddDate(0, i, 0)
			sessions(t, cal, m, m)
		}

		sessions(t, cal, start.AddDate(0, 36, 0), start.AddDate(0, 36, 0)) // newest: still kept
		expect(client, month("1996-11-01", "1996-11-30")).Return(nil, nil)
		sessions(t, cal, start, start) // oldest: evicted, fetched again
	})
}

// FR-033, research R4: when Alpaca fails, an expired month is still served.
func TestCalendar_ServesExpiredMonthWhenAlpacaFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cal, client := newCalendar(t)
		nov := month("1999-11-01", "1999-11-30")
		// 1 December 12:00 UTC is 07:00 in New York, so December is touched too.
		from, to := utc(1999, 11, 29, 0, 0), utc(1999, 12, 1, 12, 0)
		expect(client, nov).Return([]alpaca.CalendarDay{nov30}, nil)
		expect(client, month("1999-12-01", "1999-12-31")).Return(nil, nil)
		sessions(t, cal, from, to)

		time.Sleep(25 * time.Hour)
		client.EXPECT().Calendar(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(nil, &alpaca.APIError{Status: 503}).AnyTimes()

		got := sessions(t, cal, from, to)
		if len(got) != 1 || got[0].Date != "1999-11-30" {
			t.Fatalf("sessions = %+v, want the kept November", got)
		}
	})
}

// Research R8: nothing kept → busy (429, with the wait) or unavailable (anything else).
func TestCalendar_FailureWithNothingKept(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		check  func(error) bool
		expect string
	}{
		{"429", &alpaca.APIError{Status: 429, RetryAfter: 9 * time.Second},
			func(err error) bool { b, ok := err.(*bars.BusyError); return ok && b.RetryAfter == 9*time.Second }, "BusyError{9s}"},
		{"500", &alpaca.APIError{Status: 500}, func(err error) bool { return err == bars.ErrUnavailable }, "ErrUnavailable"},
		{"network", context.DeadlineExceeded, func(err error) bool { return err == bars.ErrUnavailable }, "ErrUnavailable"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cal, client := newCalendar(t)
				client.EXPECT().Calendar(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, c.err)

				_, err := cal.Sessions(context.Background(), utc(1999, 11, 10, 0, 0), utc(1999, 11, 11, 0, 0))

				if !c.check(err) {
					t.Fatalf("err = %#v, want %s", err, c.expect)
				}
			})
		})
	}
}
