package alpaca

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

const mostActivesBody = `{
  "last_updated": "2026-12-17T00:59:00.059996474Z",
  "most_actives": [
    { "symbol": "OLB",  "trade_count": 450486,  "volume": 471163510 },
    { "symbol": "NVDA", "trade_count": 3105952, "volume": 308741430 }
  ]
}`

func newTestClient(t *testing.T, h http.HandlerFunc) Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewClient(Config{DataURL: srv.URL, APIKey: "key-id", SecretKey: "secret"})
}

func TestMostActives_SendsKeysAndQuery(t *testing.T) {
	var got *http.Request
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(context.Background())
		_, _ = w.Write([]byte(mostActivesBody))
	})

	if _, err := c.MostActives(context.Background(), "volume", 24); err != nil {
		t.Fatalf("MostActives: %v", err)
	}

	if got.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", got.Method)
	}
	if got.URL.Path != "/v1beta1/screener/stocks/most-actives" {
		t.Errorf("path = %s", got.URL.Path)
	}
	if v := got.URL.Query().Get("by"); v != "volume" {
		t.Errorf("by = %q, want volume", v)
	}
	if v := got.URL.Query().Get("top"); v != "24" {
		t.Errorf("top = %q, want 24", v)
	}
	if v := got.Header.Get("APCA-API-KEY-ID"); v != "key-id" {
		t.Errorf("APCA-API-KEY-ID = %q", v)
	}
	if v := got.Header.Get("APCA-API-SECRET-KEY"); v != "secret" {
		t.Errorf("APCA-API-SECRET-KEY = %q", v)
	}
}

func TestMostActives_Decodes(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mostActivesBody))
	})

	res, err := c.MostActives(context.Background(), "volume", 24)
	if err != nil {
		t.Fatalf("MostActives: %v", err)
	}

	want := time.Date(2026, 12, 17, 0, 59, 0, 59996474, time.UTC)
	if !res.LastUpdated.Equal(want) {
		t.Errorf("LastUpdated = %v, want %v", res.LastUpdated, want)
	}
	if len(res.MostActives) != 2 {
		t.Fatalf("len(MostActives) = %d, want 2", len(res.MostActives))
	}
	first := res.MostActives[0]
	if first.Symbol != "OLB" || first.Volume != 471163510 || first.TradeCount != 450486 {
		t.Errorf("first = %+v", first)
	}
}

func TestMostActives_ErrorStatus(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"message":"nope"}`))
			})

			_, err := c.MostActives(context.Background(), "volume", 24)

			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %v, want *APIError", err)
			}
			if apiErr.Status != status {
				t.Errorf("Status = %d, want %d", apiErr.Status, status)
			}
		})
	}
}

func TestMostActives_CancelledContext(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mostActivesBody))
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := c.MostActives(ctx, "volume", 24); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

// Research R8: a 429 keeps how long Alpaca asked us to wait.
func TestGet_TooManyRequestsKeepsRetryAfter(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	_, err := c.MostActives(context.Background(), "volume", 24)

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusTooManyRequests || apiErr.RetryAfter != 7*time.Second {
		t.Fatalf("err = %#v, want *APIError{Status: 429, RetryAfter: 7s}", err)
	}
}

// Research R8: Retry-After wins; otherwise X-RateLimit-Reset (Unix seconds) minus now; clamped to 1–60 s.
func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	reset := func(d time.Duration) string { return strconv.FormatInt(now.Add(d).Unix(), 10) }
	cases := []struct {
		name   string
		header map[string]string
		want   time.Duration
	}{
		{"retry-after", map[string]string{"Retry-After": "7"}, 7 * time.Second},
		{"retry-after wins over reset", map[string]string{"Retry-After": "3", "X-RateLimit-Reset": reset(40 * time.Second)}, 3 * time.Second},
		{"retry-after clamped high", map[string]string{"Retry-After": "120"}, 60 * time.Second},
		{"reset only", map[string]string{"X-RateLimit-Reset": reset(30 * time.Second)}, 30 * time.Second},
		{"reset in the past", map[string]string{"X-RateLimit-Reset": reset(-5 * time.Second)}, time.Second},
		{"reset far away", map[string]string{"X-RateLimit-Reset": reset(10 * time.Minute)}, 60 * time.Second},
		{"neither", nil, 0},
		{"garbage", map[string]string{"Retry-After": "soon", "X-RateLimit-Reset": "later"}, 0},
	}
	for _, c := range cases {
		h := http.Header{}
		for k, v := range c.header {
			h.Set(k, v)
		}
		if got := retryAfter(h, now); got != c.want {
			t.Errorf("%s: retryAfter = %v, want %v", c.name, got, c.want)
		}
	}
}
