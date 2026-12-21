package bars_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	alpacamocks "github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca/mocks"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/bars"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

var (
	stockAsset  = alpaca.Asset{Class: alpaca.ClassUSEquity, Exchange: "NASDAQ", Status: "active"}
	cryptoAsset = alpaca.Asset{Class: alpaca.ClassCrypto, Exchange: "CRYPTO", Status: "active"}
	win         = bars.Window{From: utc(2026, 12, 16, 9, 0), To: utc(2026, 12, 16, 10, 0)}
)

func newRepo(t *testing.T) (bars.Repository, *alpacamocks.MockClient, *observer.ObservedLogs) {
	t.Helper()
	core, logs := observer.New(zapcore.DebugLevel)
	client := alpacamocks.NewMockClient(gomock.NewController(t))
	return bars.NewRepository(client, zap.New(core)), client, logs
}

func kind(t *testing.T, repo bars.Repository, symbol string) bars.Kind {
	t.Helper()
	k, err := repo.Kind(context.Background(), symbol)
	if err != nil {
		t.Fatalf("Kind(%s): %v", symbol, err)
	}
	return k
}

func fetch(t *testing.T, repo bars.Repository, symbol string, k bars.Kind, res bars.Resolution, w bars.Window) []bars.Bar {
	t.Helper()
	got, err := repo.Bars(context.Background(), symbol, k, res, w)
	if err != nil {
		t.Fatalf("Bars: %v", err)
	}
	return got
}

func upstreamBar(t time.Time, c float64) alpaca.Bar {
	return alpaca.Bar{T: t, O: c - 1, H: c + 1, L: c - 2, C: c, V: 0.5, N: 3, VW: c - 0.5}
}

// FR-006, research R10: the asset class decides the kind; unknown symbols are Unknown, not errors.
func TestKind_FromAssetClass(t *testing.T) {
	cases := []struct {
		name  string
		asset alpaca.Asset
		err   error
		want  bars.Kind
	}{
		{"stock", stockAsset, nil, bars.Stock},
		{"crypto", cryptoAsset, nil, bars.Crypto},
		{"other class", alpaca.Asset{Class: "us_option"}, nil, bars.Unknown},
		{"not found", alpaca.Asset{}, alpaca.ErrNotFound, bars.Unknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, client, _ := newRepo(t)
			client.EXPECT().Asset(gomock.Any(), "AAPL").Return(c.asset, c.err)

			if got := kind(t, repo, "AAPL"); got != c.want {
				t.Errorf("Kind = %v, want %v", got, c.want)
			}
		})
	}
}

// Research R7: assets are kept 24 hours; "not found" 1 hour.
func TestKind_KeepsAssets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo, client, _ := newRepo(t)
		client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
		client.EXPECT().Asset(gomock.Any(), "NOPE").Return(alpaca.Asset{}, alpaca.ErrNotFound)
		kind(t, repo, "AAPL")
		kind(t, repo, "NOPE")

		time.Sleep(59 * time.Minute)
		kind(t, repo, "AAPL")
		kind(t, repo, "NOPE")

		time.Sleep(2 * time.Minute) // not-found expired, the asset kept
		client.EXPECT().Asset(gomock.Any(), "NOPE").Return(alpaca.Asset{}, alpaca.ErrNotFound)
		kind(t, repo, "AAPL")
		kind(t, repo, "NOPE")

		time.Sleep(23 * time.Hour)
		client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
		kind(t, repo, "AAPL")
	})
}

// FR-006, FR-022, FR-023, research R2: stocks and crypto go to their own endpoints with the
// kept asset; bars outside [from, to) are dropped (Alpaca's end is inclusive); fields map.
func TestBars_RoutesTrimsAndMaps(t *testing.T) {
	repo, client, _ := newRepo(t)
	client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
	client.EXPECT().Asset(gomock.Any(), "BTCUSD").Return(cryptoAsset, nil)
	client.EXPECT().StockBars(gomock.Any(), stockAsset, "5Min", win.From, win.To).Return([]alpaca.Bar{
		upstreamBar(win.From.Add(-5*time.Minute), 1), // before the window
		upstreamBar(win.From, 2),
		upstreamBar(win.To.Add(-5*time.Minute), 3),
		upstreamBar(win.To, 4), // Alpaca's inclusive end
	}, nil)
	client.EXPECT().CryptoBars(gomock.Any(), cryptoAsset, "5Min", win.From, win.To).Return([]alpaca.Bar{upstreamBar(win.From, 9)}, nil)

	stock := fetch(t, repo, "AAPL", kind(t, repo, "AAPL"), bars.Res5Min, win)
	crypto := fetch(t, repo, "BTCUSD", kind(t, repo, "BTCUSD"), bars.Res5Min, win)

	if len(stock) != 2 || stock[0].Close != 2 || stock[1].Close != 3 {
		t.Fatalf("stock bars = %+v, want closes 2 and 3", stock)
	}
	want := bars.Bar{Time: win.From, Open: 1, High: 3, Low: 0, Close: 2, Volume: 0.5, TradeCount: 3, VWAP: 1.5}
	if stock[0] != want {
		t.Errorf("bar = %+v, want %+v", stock[0], want)
	}
	if len(crypto) != 1 || crypto[0].Close != 9 {
		t.Errorf("crypto bars = %+v", crypto)
	}
}

// FR-024: an unknown instrument has no bars and costs no call.
func TestBars_UnknownMakesNoCall(t *testing.T) {
	repo, _, _ := newRepo(t)

	if got := fetch(t, repo, "NOPE", bars.Unknown, bars.Res5Min, win); len(got) != 0 {
		t.Fatalf("bars = %v, want none", got)
	}
}

// FR-032, SC-004: the same request within an hour reuses the result; after an hour it asks again.
func TestBars_KeptOneHour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo, client, _ := newRepo(t)
		client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
		k := kind(t, repo, "AAPL")
		client.EXPECT().StockBars(gomock.Any(), stockAsset, "5Min", win.From, win.To).Return([]alpaca.Bar{upstreamBar(win.From, 1)}, nil)
		fetch(t, repo, "AAPL", k, bars.Res5Min, win)

		time.Sleep(59 * time.Minute)
		if got := fetch(t, repo, "AAPL", k, bars.Res5Min, win); len(got) != 1 {
			t.Fatalf("kept bars = %v", got)
		}

		time.Sleep(2 * time.Minute)
		client.EXPECT().StockBars(gomock.Any(), stockAsset, "5Min", win.From, win.To).Return(nil, nil)
		fetch(t, repo, "AAPL", k, bars.Res5Min, win)
	})
}

// Clarification 2026-12-19: kept per symbol, resolution and window. A window whose end moved
// one bar, or another resolution, asks again.
func TestBars_KeyIncludesResolutionAndWindow(t *testing.T) {
	repo, client, _ := newRepo(t)
	client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
	k := kind(t, repo, "AAPL")
	later := bars.Window{From: win.From, To: win.To.Add(5 * time.Minute)}
	client.EXPECT().StockBars(gomock.Any(), stockAsset, "5Min", win.From, win.To).Return(nil, nil)
	client.EXPECT().StockBars(gomock.Any(), stockAsset, "5Min", later.From, later.To).Return(nil, nil)
	client.EXPECT().StockBars(gomock.Any(), stockAsset, "30Min", win.From, win.To).Return(nil, nil)

	fetch(t, repo, "AAPL", k, bars.Res5Min, win)
	fetch(t, repo, "AAPL", k, bars.Res5Min, later)
	fetch(t, repo, "AAPL", k, bars.Res30Min, win)
	fetch(t, repo, "AAPL", k, bars.Res5Min, win) // kept
}

// Research R7: requests that miss together share one upstream call.
func TestBars_ConcurrentMissesShareOneCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo, client, _ := newRepo(t)
		client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
		k := kind(t, repo, "AAPL")
		client.EXPECT().StockBars(gomock.Any(), stockAsset, "5Min", win.From, win.To).
			DoAndReturn(func(context.Context, alpaca.Asset, string, time.Time, time.Time) ([]alpaca.Bar, error) {
				time.Sleep(time.Second) // everyone else arrives while this call is out
				return []alpaca.Bar{upstreamBar(win.From, 7)}, nil
			}).Times(1)

		var wg sync.WaitGroup
		results := make([][]bars.Bar, 10)
		for i := range results {
			wg.Go(func() {
				got, err := repo.Bars(context.Background(), "AAPL", k, bars.Res5Min, win)
				if err != nil {
					t.Errorf("Bars: %v", err)
				}
				results[i] = got
			})
		}
		wg.Wait()

		for i, got := range results {
			if len(got) != 1 || got[0].Close != 7 {
				t.Errorf("caller %d got %v", i, got)
			}
		}
	})
}

// Research R2: past the page limit, the bars read are used and the event is logged.
func TestBars_PageLimitKeepsWhatWasRead(t *testing.T) {
	repo, client, logs := newRepo(t)
	client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
	k := kind(t, repo, "AAPL")
	client.EXPECT().StockBars(gomock.Any(), stockAsset, "5Min", win.From, win.To).
		Return([]alpaca.Bar{upstreamBar(win.From, 1)}, alpaca.ErrPageLimit)

	if got := fetch(t, repo, "AAPL", k, bars.Res5Min, win); len(got) != 1 {
		t.Fatalf("bars = %v, want the one read", got)
	}
	if logs.FilterLevelExact(zapcore.WarnLevel).Len() != 1 {
		t.Errorf("warn logs = %v, want one", logs.All())
	}
}

// Research R7: at most 500 results are kept; the oldest goes first.
func TestBars_KeepsAtMost500(t *testing.T) {
	repo, client, _ := newRepo(t)
	client.EXPECT().Asset(gomock.Any(), "BTCUSD").Return(cryptoAsset, nil)
	k := kind(t, repo, "BTCUSD")
	client.EXPECT().CryptoBars(gomock.Any(), cryptoAsset, "5Min", gomock.Any(), gomock.Any()).Return(nil, nil).Times(502)
	window := func(i int) bars.Window {
		from := win.From.Add(time.Duration(i) * time.Hour)
		return bars.Window{From: from, To: from.Add(time.Hour)}
	}
	for i := range 501 {
		fetch(t, repo, "BTCUSD", k, bars.Res5Min, window(i))
	}

	fetch(t, repo, "BTCUSD", k, bars.Res5Min, window(500)) // newest: kept
	fetch(t, repo, "BTCUSD", k, bars.Res5Min, window(0))   // oldest: evicted, asked again
}

// FR-033, US3 scenario 1: a failed call with a kept copy, fresh or expired, serves the copy
// and logs a warning with the status only.
func TestBars_ServesKeptCopyWhenAlpacaFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo, client, logs := newRepo(t)
		client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
		k := kind(t, repo, "AAPL")
		client.EXPECT().StockBars(gomock.Any(), stockAsset, "5Min", win.From, win.To).Return([]alpaca.Bar{upstreamBar(win.From, 5)}, nil)
		fetch(t, repo, "AAPL", k, bars.Res5Min, win)

		time.Sleep(2 * time.Hour) // expired, but still kept
		client.EXPECT().StockBars(gomock.Any(), stockAsset, "5Min", win.From, win.To).Return(nil, &alpaca.APIError{Status: 503})

		got := fetch(t, repo, "AAPL", k, bars.Res5Min, win)
		if len(got) != 1 || got[0].Close != 5 {
			t.Fatalf("bars = %v, want the kept copy", got)
		}
		warns := logs.FilterLevelExact(zapcore.WarnLevel).All()
		if len(warns) != 1 || warns[0].ContextMap()["status"] != int64(503) {
			t.Fatalf("warn logs = %+v, want one with status 503", warns)
		}
		for _, f := range warns[0].Context {
			if f.Key == "url" || f.Key == "query" || f.Key == "error" {
				t.Errorf("log field %q may leak the request", f.Key)
			}
		}
	})
}

// US3 scenario 2, research R8: nothing kept → busy or unavailable; a rejected key is an error log.
func TestBars_FailureWithNothingKept(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantBusy time.Duration // -1: want ErrUnavailable
		level    zapcore.Level
	}{
		{"429", &alpaca.APIError{Status: 429, RetryAfter: 12 * time.Second}, 12 * time.Second, zapcore.WarnLevel},
		{"429 without a wait", &alpaca.APIError{Status: 429}, 0, zapcore.WarnLevel},
		{"500", &alpaca.APIError{Status: 500}, -1, zapcore.WarnLevel},
		{"network", context.DeadlineExceeded, -1, zapcore.WarnLevel},
		{"401", &alpaca.APIError{Status: 401}, -1, zapcore.ErrorLevel},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, client, logs := newRepo(t)
			client.EXPECT().CryptoBars(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, c.err)
			client.EXPECT().Asset(gomock.Any(), "BTCUSD").Return(cryptoAsset, nil)
			k := kind(t, repo, "BTCUSD")

			_, err := repo.Bars(context.Background(), "BTCUSD", k, bars.Res5Min, win)

			var busy *bars.BusyError
			switch {
			case c.wantBusy >= 0 && (!errors.As(err, &busy) || busy.RetryAfter != c.wantBusy):
				t.Errorf("err = %#v, want BusyError{%s}", err, c.wantBusy)
			case c.wantBusy < 0 && !errors.Is(err, bars.ErrUnavailable):
				t.Errorf("err = %v, want ErrUnavailable", err)
			}
			if logs.FilterLevelExact(c.level).Len() != 1 {
				t.Errorf("logs = %+v, want one at %s", logs.All(), c.level)
			}
		})
	}
}

// Research R7, R8: a failed asset lookup serves the kept asset; with none kept it is an error,
// not Unknown, so an outage never looks like "no such symbol".
func TestKind_FailedLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo, client, _ := newRepo(t)
		client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
		kind(t, repo, "AAPL")
		time.Sleep(25 * time.Hour)
		client.EXPECT().Asset(gomock.Any(), "AAPL").Return(alpaca.Asset{}, &alpaca.APIError{Status: 503})

		if got := kind(t, repo, "AAPL"); got != bars.Stock {
			t.Errorf("Kind = %v, want the kept Stock", got)
		}

		client.EXPECT().Asset(gomock.Any(), "MSFT").Return(alpaca.Asset{}, &alpaca.APIError{Status: 503})
		if _, err := repo.Kind(context.Background(), "MSFT"); !errors.Is(err, bars.ErrUnavailable) {
			t.Errorf("err = %v, want ErrUnavailable", err)
		}
	})
}

// Feature 006 research R9: a 1Min window asks Alpaca for the 1Min timeframe.
func TestBars_OneMinuteTimeframe(t *testing.T) {
	repo, client, _ := newRepo(t)
	client.EXPECT().Asset(gomock.Any(), "AAPL").Return(stockAsset, nil)
	k := kind(t, repo, "AAPL")
	client.EXPECT().StockBars(gomock.Any(), stockAsset, "1Min", win.From, win.To).Return(nil, nil)
	fetch(t, repo, "AAPL", k, bars.Res1Min, win)
}

func TestBeforeCachesAndReturnsOldestFirst(t *testing.T) {
	repo, client, _ := newRepo(t)
	client.EXPECT().Asset(gomock.Any(), "SPCX").Return(stockAsset, nil)
	before := win.To
	client.EXPECT().BarsBefore(gomock.Any(), stockAsset, "30Min", before, 201).Return([]alpaca.Bar{
		upstreamBar(before.Add(-30*time.Minute), 2), upstreamBar(before.Add(-14*24*time.Hour), 1),
	}, nil)
	for range 2 {
		got, err := repo.Before(context.Background(), "SPCX", bars.Stock, bars.Res30Min, before)
		if err != nil || len(got) != 2 || got[0].Close != 1 || got[1].Close != 2 {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
}
