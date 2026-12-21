package bars_test

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/bars"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/bars/mocks"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/symbol"
	"go.uber.org/mock/gomock"
)

// Inside a synctest bubble now is 2000-01-01 00:00 UTC, a Saturday; Friday 1999-12-31 traded.
var (
	bubbleNow = utc(2000, 1, 1, 0, 0)
	friday    = bars.Session{Date: "1999-12-31", Start: utc(1999, 12, 31, 9, 0), End: utc(2000, 1, 1, 1, 0)}
	thursday  = bars.Session{Date: "1999-12-30", Start: utc(1999, 12, 30, 9, 0), End: utc(1999, 12, 31, 1, 0)}
	oneBar    = []bars.Bar{{Time: utc(1999, 12, 31, 9, 0), Close: 1}}
)

type serviceDeps struct {
	repo *mocks.MockRepository
	cal  *mocks.MockCalendar
	svc  bars.Service
}

func newService(t *testing.T) serviceDeps {
	t.Helper()
	ctrl := gomock.NewController(t)
	d := serviceDeps{repo: mocks.NewMockRepository(ctrl), cal: mocks.NewMockCalendar(ctrl)}
	d.svc = bars.NewService(d.repo, d.cal)
	return d
}

// Plan *Service*: Kind, then Sessions (stocks only, month of now and the one before), then Bars
// with the resolved window.
func TestService_StockPeriod(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		want := bars.Window{From: friday.Start, To: bubbleNow}
		gomock.InOrder(
			d.repo.EXPECT().Kind(gomock.Any(), "AAPL").Return(bars.Stock, nil),
			d.cal.EXPECT().Sessions(gomock.Any(), bubbleNow.AddDate(0, -1, 0), bubbleNow).Return([]bars.Session{thursday, friday}, nil),
			d.repo.EXPECT().Bars(gomock.Any(), "AAPL", bars.Stock, bars.Res5Min, want).Return(oneBar, nil),
			d.repo.EXPECT().Before(gomock.Any(), "AAPL", bars.Stock, bars.Res5Min, want.From).Return([]bars.Bar{{Time: thursday.Start}}, nil),
		)

		got, err := d.svc.Bars(context.Background(), "aapl", url.Values{"period": {"1D"}})

		if err != nil {
			t.Fatal(err)
		}
		if got.Symbol != "AAPL" || got.Period != bars.Period1D || got.Resolution != bars.Res5Min ||
			got.Window != want || !got.HasMore || len(got.Bars) != 1 {
			t.Errorf("Result = %+v", got)
		}
	})
}

func TestService_CryptoSkipsCalendar(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		want := bars.Window{From: bubbleNow.Add(-24 * time.Hour), To: bubbleNow}
		d.repo.EXPECT().Kind(gomock.Any(), "BTCUSD").Return(bars.Crypto, nil)
		d.repo.EXPECT().Bars(gomock.Any(), "BTCUSD", bars.Crypto, bars.Res5Min, want).Return(oneBar, nil)
		d.repo.EXPECT().Before(gomock.Any(), "BTCUSD", bars.Crypto, bars.Res5Min, want.From).Return([]bars.Bar{{Time: want.From.Add(-time.Hour)}}, nil)

		got, err := d.svc.Bars(context.Background(), "BTCUSD", url.Values{"period": {"1D"}})

		if err != nil || got.Window != want || !got.HasMore {
			t.Errorf("Result = %+v, err = %v", got, err)
		}
	})
}

// FR-024, research R10: unknown → empty, hasMore false, trailing window, no calendar or bars call.
func TestService_UnknownIsEmpty(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		d.repo.EXPECT().Kind(gomock.Any(), "NOPE").Return(bars.Unknown, nil)

		got, err := d.svc.Bars(context.Background(), "NOPE", url.Values{"period": {"1D"}})

		if err != nil || got.HasMore || len(got.Bars) != 0 || got.Symbol != "NOPE" ||
			got.Window != (bars.Window{From: bubbleNow.Add(-24 * time.Hour), To: bubbleNow}) {
			t.Errorf("Result = %+v, err = %v", got, err)
		}
	})
}

// A period is terminal only when the earlier lookup also finds nothing.
func TestService_NoBarsHasNoMore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		d.repo.EXPECT().Kind(gomock.Any(), "BTCUSD").Return(bars.Crypto, nil)
		d.repo.EXPECT().Bars(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil)
		d.repo.EXPECT().Before(gomock.Any(), "BTCUSD", bars.Crypto, bars.Res30Min, gomock.Any()).Return(nil, nil)

		got, err := d.svc.Bars(context.Background(), "BTCUSD", url.Values{"period": {"1W"}})

		if err != nil || got.HasMore {
			t.Errorf("Result = %+v, err = %v", got, err)
		}
	})
}

// Invalid requests are refused before any repository call (the mocks expect none).
func TestService_InvalidQueryMakesNoCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		for _, c := range []struct {
			symbol string
			q      url.Values
			want   error
		}{
			{"a b", url.Values{"period": {"1D"}}, symbol.ErrInvalid},
			{"AAPL", url.Values{}, bars.ErrInvalidQuery},
			{"AAPL", url.Values{"period": {"2D"}}, bars.ErrInvalidPeriod},
		} {
			if _, err := d.svc.Bars(context.Background(), c.symbol, c.q); !errors.Is(err, c.want) {
				t.Errorf("%s %v: err = %v, want %v", c.symbol, c.q, err, c.want)
			}
		}
	})
}

// FR-017: too many bars is refused before Bars.
func TestService_WindowTooLargeStopsBeforeBars(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		d.repo.EXPECT().Kind(gomock.Any(), "BTCUSD").Return(bars.Crypto, nil)
		q := url.Values{"resolution": {"5Min"},
			"from": {strconv.FormatInt(bubbleNow.Add(-2001*5*time.Minute).Unix(), 10)},
			"to":   {strconv.FormatInt(bubbleNow.Unix(), 10)}}

		if _, err := d.svc.Bars(context.Background(), "BTCUSD", q); !errors.Is(err, bars.ErrWindowTooLarge) {
			t.Errorf("err = %v, want ErrWindowTooLarge", err)
		}
	})
}

// Repository and calendar errors pass through unchanged.
func TestService_ErrorsPassThrough(t *testing.T) {
	busy := &bars.BusyError{RetryAfter: 3 * time.Second}
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		d.repo.EXPECT().Kind(gomock.Any(), "AAPL").Return(bars.Unknown, bars.ErrUnavailable)
		if _, err := d.svc.Bars(context.Background(), "AAPL", url.Values{"period": {"1D"}}); err != bars.ErrUnavailable {
			t.Errorf("Kind failure: err = %v", err)
		}

		d.repo.EXPECT().Kind(gomock.Any(), "AAPL").Return(bars.Stock, nil)
		d.cal.EXPECT().Sessions(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, busy)
		if _, err := d.svc.Bars(context.Background(), "AAPL", url.Values{"period": {"1D"}}); err != busy {
			t.Errorf("calendar failure: err = %v", err)
		}

		d.repo.EXPECT().Kind(gomock.Any(), "BTCUSD").Return(bars.Crypto, nil)
		d.repo.EXPECT().Bars(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, busy)
		if _, err := d.svc.Bars(context.Background(), "BTCUSD", url.Values{"period": {"1D"}}); err != busy {
			t.Errorf("bars failure: err = %v", err)
		}
	})
}

// US2: an explicit stock window in the night between Thursday's and Friday's sessions moves to
// end at Thursday's close, keeping its length; the calendar covers the month of to and the one
// before; the result has no period and reports the moved window.
func TestService_ExplicitWindowIsMoved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		from, to := utc(1999, 12, 31, 3, 0), utc(1999, 12, 31, 5, 0)
		moved := bars.Window{From: utc(1999, 12, 30, 23, 0), To: thursday.End}
		d.repo.EXPECT().Kind(gomock.Any(), "AAPL").Return(bars.Stock, nil)
		d.cal.EXPECT().Sessions(gomock.Any(), to.AddDate(0, -1, 0), to).Return([]bars.Session{thursday, friday}, nil)
		d.repo.EXPECT().Bars(gomock.Any(), "AAPL", bars.Stock, bars.Res1Hour, moved).Return(oneBar, nil)
		q := url.Values{"resolution": {"1Hour"},
			"from": {strconv.FormatInt(from.Unix(), 10)}, "to": {strconv.FormatInt(to.Unix(), 10)}}

		got, err := d.svc.Bars(context.Background(), "AAPL", q)

		if err != nil || got.Period != "" || got.Resolution != bars.Res1Hour || got.Window != moved || !got.HasMore {
			t.Errorf("Result = %+v, err = %v", got, err)
		}
	})
}

func TestOlderPages(t *testing.T) {
	before := utc(2024, 12, 16, 9, 0)
	for _, count := range []int{0, 45, 200, 201} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			d := newService(t)
			points := make([]bars.Bar, count)
			for i := range points {
				points[i].Time = before.Add(-21 * 24 * time.Hour).Add(time.Duration(i-count) * 30 * time.Minute)
			}
			d.repo.EXPECT().Kind(gomock.Any(), "SPCX").Return(bars.Stock, nil)
			d.repo.EXPECT().Before(gomock.Any(), "SPCX", bars.Stock, bars.Res30Min, before).Return(points, nil)
			got, err := d.svc.Bars(context.Background(), "spcx", url.Values{"resolution": {"30Min"}, "before": {strconv.FormatInt(before.Unix(), 10)}})
			if err != nil || got.HasMore != (count > 200) || len(got.Bars) != min(count, 200) || !got.Window.To.Equal(before) || !got.Window.From.Before(before) {
				t.Fatalf("page = %+v, err = %v", got, err)
			}
			if count > 0 && (got.Window.From != points[max(0, count-200)].Time || got.Bars[0].Time != got.Window.From || got.Bars[len(got.Bars)-1] != points[count-1]) {
				t.Fatal("wrong cursor or dropped newest bar")
			}
		})
	}
}

func TestPeriodWithGap(t *testing.T) {
	for _, fail := range []bool{false, true} {
		d := newService(t)
		d.repo.EXPECT().Kind(gomock.Any(), "BTCUSD").Return(bars.Crypto, nil)
		d.repo.EXPECT().Bars(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil)
		probe := d.repo.EXPECT().Before(gomock.Any(), "BTCUSD", bars.Crypto, bars.Res30Min, gomock.Any())
		if fail {
			probe.Return(nil, bars.ErrUnavailable)
		} else {
			probe.Return(oneBar, nil)
		}
		got, err := d.svc.Bars(context.Background(), "BTCUSD", url.Values{"period": {"1W"}})
		if fail && !errors.Is(err, bars.ErrUnavailable) || !fail && (err != nil || !got.HasMore || len(got.Bars) != 0) {
			t.Fatalf("gap: %+v %v", got, err)
		}
	}
}

func TestInvalidCursors(t *testing.T) {
	for _, raw := range []string{"before=123", "before=123&resolution=1Min", "resolution=5Min&before=0", "resolution=5Min&before=9999999999", "period=1D&before=123", "resolution=5Min&before=123&from=0&to=123", "resolution=5Min&before=bad"} {
		q, _ := url.ParseQuery(raw)
		if _, err := bars.ParseQuery("SPCX", q, bubbleNow); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
