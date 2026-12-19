package alpaca

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

// Captured 2026-12-19 after hours (dtos.md §2): BTCUSD and NOSUCHSYM are left out; ap is 0.
const snapshotsBody = `{
  "AAPL": {
    "latestTrade":  { "c": ["@","T"], "i": 36012, "p": 337.56, "s": 40, "t": "2026-12-18T21:24:11.366390406Z", "x": "V", "z": "C" },
    "latestQuote":  { "ap": 0, "as": 0, "ax": " ", "bp": 321.54, "bs": 40, "bx": "V", "c": ["R"], "t": "2026-12-18T21:00:01.586835081Z", "z": "C" },
    "minuteBar":    { "c": 337.56, "h": 337.56, "l": 337.56, "n": 1, "o": 337.56, "t": "2026-12-18T21:24:00Z", "v": 40, "vw": 337.56 },
    "dailyBar":     { "c": 337.98, "h": 338.61, "l": 326.41, "n": 36012, "o": 331.88, "t": "2026-12-18T05:00:00Z", "v": 1967658, "vw": 335.710702 },
    "prevDailyBar": { "c": 328.68, "h": 329.885, "l": 324.99, "n": 33793, "o": 326.095, "t": "2026-12-17T05:00:00Z", "v": 2214201, "vw": 328.042717 }
  },
  "BRK.B": {
    "latestQuote":  { "ap": 501.2, "as": 1, "ax": "V", "bp": 500.8, "bs": 2, "bx": "V", "c": ["R"], "t": "2026-12-18T20:59:59Z", "z": "A" }
  }
}`

// Research R7: one call, IEX feed, every symbol comma-joined, keys in headers.
func TestSnapshots_Query(t *testing.T) {
	c := newHostsClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/stocks/snapshots" {
			t.Errorf("path = %q, want /v2/stocks/snapshots", r.URL.Path)
		}
		if r.Header.Get("APCA-API-KEY-ID") != "key-id" || r.Header.Get("APCA-API-SECRET-KEY") != "secret" {
			t.Error("missing key headers")
		}
		wantQuery(t, r.URL.Query(), map[string]string{"symbols": "AAPL,BRK.B,BTCUSD", "feed": "iex"}, "currency")
		_, _ = w.Write([]byte(`{}`))
	}, nil)

	if _, err := c.Snapshots(context.Background(), []string{"AAPL", "BRK.B", "BTCUSD"}); err != nil {
		t.Fatal(err)
	}
}

// dtos.md §2: nanosecond times, ap 0 kept as 0, missing parts nil, left-out symbols absent.
func TestSnapshots_Decodes(t *testing.T) {
	c := newHostsClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(snapshotsBody))
	}, nil)

	got, err := c.Snapshots(context.Background(), []string{"AAPL", "BRK.B", "BTCUSD", "NOSUCHSYM"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("%d symbols, want 2 (AAPL, BRK.B): %v", len(got), got)
	}
	if _, ok := got["BTCUSD"]; ok {
		t.Error("BTCUSD present, want absent")
	}

	aapl := got["AAPL"]
	if aapl.LatestTrade == nil || aapl.LatestTrade.Price != 337.56 || aapl.LatestTrade.ID != 36012 {
		t.Errorf("AAPL latestTrade = %+v", aapl.LatestTrade)
	}
	if want := time.Date(2026, 12, 18, 21, 24, 11, 366390406, time.UTC); !aapl.LatestTrade.Timestamp.Equal(want) {
		t.Errorf("trade time = %v, want %v", aapl.LatestTrade.Timestamp, want)
	}
	if q := aapl.LatestQuote; q == nil || q.BidPrice != 321.54 || q.AskPrice != 0 {
		t.Errorf("AAPL latestQuote = %+v, want bp 321.54, ap 0", q)
	}
	if aapl.PrevDailyBar == nil || aapl.PrevDailyBar.C != 328.68 {
		t.Errorf("AAPL prevDailyBar = %+v, want c 328.68", aapl.PrevDailyBar)
	}

	brk := got["BRK.B"]
	if brk.LatestTrade != nil || brk.PrevDailyBar != nil {
		t.Errorf("BRK.B = %+v, want only latestQuote", brk)
	}
	if brk.LatestQuote == nil || brk.LatestQuote.AskPrice != 501.2 {
		t.Errorf("BRK.B latestQuote = %+v", brk.LatestQuote)
	}
}

// Research R7, R14: a 429 comes back as an APIError carrying how long to wait.
func TestSnapshots_TooManyRequests(t *testing.T) {
	c := newHostsClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "9")
		w.WriteHeader(http.StatusTooManyRequests)
	}, nil)

	_, err := c.Snapshots(context.Background(), []string{"AAPL"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusTooManyRequests || apiErr.RetryAfter != 9*time.Second {
		t.Fatalf("err = %#v, want 429 with RetryAfter 9s", err)
	}
}
