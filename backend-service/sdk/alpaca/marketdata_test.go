package alpaca

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"
)

var (
	aapl   = Asset{Class: ClassUSEquity, dataSymbol: "AAPL"}
	btcusd = Asset{Class: ClassCrypto, dataSymbol: "BTC/USD"}
	start  = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	end    = time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)
)

func wantQuery(t *testing.T, got url.Values, want map[string]string, absent ...string) {
	t.Helper()
	for k, v := range want {
		if got.Get(k) != v {
			t.Errorf("query %s = %q, want %q", k, got.Get(k), v)
		}
	}
	for _, k := range absent {
		if got.Has(k) {
			t.Errorf("query has %s = %q, want none", k, got.Get(k))
		}
	}
}

// Research R2: stock bars are IEX, split-adjusted, ascending, one page as large as allowed.
func TestStockBars_Query(t *testing.T) {
	c := newHostsClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/stocks/bars" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("APCA-API-KEY-ID") != "key-id" || r.Header.Get("APCA-API-SECRET-KEY") != "secret" {
			t.Error("missing key headers")
		}
		wantQuery(t, r.URL.Query(), map[string]string{
			"symbols": "AAPL", "timeframe": "5Min",
			"start": "2026-12-18T09:00:00Z", "end": "2026-12-19T01:00:00Z",
			"feed": "iex", "adjustment": "split", "limit": "10000", "sort": "asc",
		}, "page_token")
		_, _ = w.Write([]byte(`{"bars":{},"next_page_token":null}`))
	}, nil)

	if _, err := c.StockBars(context.Background(), aapl, "5Min", start, end); err != nil {
		t.Fatal(err)
	}
}

// Research R1, R2: crypto bars use Alpaca's pair symbol and no stock-only parameters.
func TestCryptoBars_Query(t *testing.T) {
	c := newHostsClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta3/crypto/us/bars" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("APCA-API-KEY-ID") != "key-id" {
			t.Error("crypto bars need keys")
		}
		wantQuery(t, r.URL.Query(), map[string]string{
			"symbols": "BTC/USD", "timeframe": "1Hour",
			"start": "2026-12-18T09:00:00Z", "end": "2026-12-19T01:00:00Z",
			"limit": "10000", "sort": "asc",
		}, "feed", "adjustment")
		_, _ = w.Write([]byte(`{"bars":{},"next_page_token":null}`))
	}, nil)

	if _, err := c.CryptoBars(context.Background(), btcusd, "1Hour", start, end); err != nil {
		t.Fatal(err)
	}
}

// Research R2: fractional volume, nanosecond times, and the symbol key.
func TestCryptoBars_Decodes(t *testing.T) {
	c := newHostsClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"bars":{"BTC/USD":[
			{"t":"2026-12-18T00:00:00.123456789Z","o":44767,"h":45383.6175,"l":44747.3135,"c":45197.6735,"v":0.108155845,"n":36,"vw":45155.268401}
		]},"next_page_token":null}`))
	}, nil)

	bars, err := c.CryptoBars(context.Background(), btcusd, "1Hour", start, end)

	if err != nil || len(bars) != 1 {
		t.Fatalf("bars = %v, %v", bars, err)
	}
	want := Bar{
		T: time.Date(2026, 12, 18, 0, 0, 0, 123456789, time.UTC),
		O: 44767, H: 45383.6175, L: 44747.3135, C: 45197.6735, V: 0.108155845, N: 36, VW: 45155.268401,
	}
	if !bars[0].T.Equal(want.T) || bars[0].V != want.V || bars[0].N != want.N || bars[0].VW != want.VW || bars[0].C != want.C {
		t.Errorf("bar = %+v, want %+v", bars[0], want)
	}
}

// Research R2: follow next_page_token until null and join the pages in order.
func TestStockBars_FollowsPages(t *testing.T) {
	calls := 0
	c := newHostsClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Query().Get("page_token") {
		case "":
			_, _ = w.Write([]byte(`{"bars":{"AAPL":[{"t":"2026-12-18T09:00:00Z","c":1,"n":1}]},"next_page_token":"p2"}`))
		case "p2":
			wantQuery(t, r.URL.Query(), map[string]string{"symbols": "AAPL", "timeframe": "5Min", "feed": "iex"})
			_, _ = w.Write([]byte(`{"bars":{"AAPL":[{"t":"2026-12-18T09:05:00Z","c":2,"n":1}]},"next_page_token":null}`))
		default:
			t.Errorf("page_token = %q", r.URL.Query().Get("page_token"))
		}
	}, nil)

	bars, err := c.StockBars(context.Background(), aapl, "5Min", start, end)

	if err != nil || calls != 2 || len(bars) != 2 || bars[0].C != 1 || bars[1].C != 2 {
		t.Fatalf("bars = %+v, calls = %d, err = %v", bars, calls, err)
	}
}

// Research R2: at most 10 pages; the bars read so far come back with ErrPageLimit.
func TestStockBars_StopsAtPageLimit(t *testing.T) {
	calls := 0
	c := newHostsClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = fmt.Fprintf(w, `{"bars":{"AAPL":[{"t":"2026-12-18T09:%02d:00Z","c":%d}]},"next_page_token":"p%d"}`, calls, calls, calls+1)
	}, nil)

	bars, err := c.StockBars(context.Background(), aapl, "5Min", start, end)

	if !errors.Is(err, ErrPageLimit) || calls != maxPages || len(bars) != maxPages {
		t.Fatalf("calls = %d, bars = %d, err = %v; want %d, %d, ErrPageLimit", calls, len(bars), err, maxPages, maxPages)
	}
}

// Research R2: nothing traded → the symbol key is missing (or bars is null) → no bars, no error.
func TestBars_MissingSymbolKeyIsEmpty(t *testing.T) {
	for _, body := range []string{`{"bars":{},"next_page_token":null}`, `{"bars":null,"next_page_token":null}`} {
		c := newHostsClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }, nil)

		bars, err := c.StockBars(context.Background(), aapl, "1Day", start, end)

		if err != nil || len(bars) != 0 {
			t.Errorf("%s: bars = %v, err = %v; want none", body, bars, err)
		}
	}
}

// Research R8
func TestBars_TooManyRequests(t *testing.T) {
	c := newHostsClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "12")
		w.WriteHeader(http.StatusTooManyRequests)
	}, nil)

	_, err := c.CryptoBars(context.Background(), btcusd, "5Min", start, end)

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusTooManyRequests || apiErr.RetryAfter != 12*time.Second {
		t.Fatalf("err = %#v, want 429 with RetryAfter 12s", err)
	}
}

func TestBarsBeforeExclusiveAndLimited(t *testing.T) {
	calls := 0
	c := newHostsClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		wantQuery(t, r.URL.Query(), map[string]string{"sort": "desc", "limit": "2", "end": "2026-12-18T08:59:59Z", "symbols": "AAPL", "feed": "iex", "adjustment": "split"})
		if r.URL.Query().Get("start") == "" {
			t.Error("missing lower bound")
		}
		if calls == 1 {
			_, _ = w.Write([]byte(`{"bars":{"AAPL":[{"t":"2026-12-17T10:00:00Z"}]},"next_page_token":"more"}`))
		} else {
			if r.URL.Query().Get("page_token") != "more" {
				t.Error("missing page token")
			}
			_, _ = w.Write([]byte(`{"bars":{"AAPL":[{"t":"2026-12-15T10:00:00Z"}]},"next_page_token":"unused"}`))
		}
	}, nil)
	got, err := c.BarsBefore(context.Background(), aapl, "30Min", start, 2)
	if err != nil || len(got) != 2 || calls != 2 {
		t.Fatalf("%+v %v calls=%d", got, err, calls)
	}
}

func TestCryptoBarsBefore(t *testing.T) {
	c := newHostsClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta3/crypto/us/bars" {
			t.Error(r.URL.Path)
		}
		wantQuery(t, r.URL.Query(), map[string]string{"symbols": "BTC/USD", "sort": "desc", "limit": "201"}, "feed", "adjustment")
		_, _ = w.Write([]byte(`{"bars":{}}`))
	}, nil)
	if _, err := c.BarsBefore(context.Background(), btcusd, "30Min", start, 201); err != nil {
		t.Fatal(err)
	}
}
