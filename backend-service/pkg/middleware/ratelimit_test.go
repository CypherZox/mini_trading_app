package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"
)

var proxies = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}

func send(h http.Handler, remote, forwarded string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.RemoteAddr = remote
	if forwarded != "" {
		r.Header.Set("X-Forwarded-For", forwarded)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func newLimited(perMinute, burst int) (*rateLimiter, http.Handler) {
	l := NewRateLimiter(RateLimitConfig{PerMinute: perMinute, Burst: burst, TrustedProxies: proxies}).(*rateLimiter)
	return l, l.Limit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func TestRateLimiterBurstThenRefill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, h := newLimited(6, 2) // one token every 10s
		const ip = "203.0.113.1:1000"

		for i := range 2 {
			if got := send(h, ip, "").Code; got != http.StatusOK {
				t.Fatalf("request %d: got %d, want 200", i, got)
			}
		}
		for range 3 { // repeated rejections must not extend the wait
			w := send(h, ip, "")
			if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "10" {
				t.Fatalf("got %d, Retry-After %q; want 429, 10", w.Code, w.Header().Get("Retry-After"))
			}
		}
		if got := send(h, "203.0.113.2:1000", "").Code; got != http.StatusOK {
			t.Fatalf("other IP: got %d, want 200", got)
		}

		time.Sleep(10 * time.Second)
		if got := send(h, ip, "").Code; got != http.StatusOK {
			t.Fatalf("after refill: got %d, want 200", got)
		}
		if got := send(h, ip, "").Code; got != http.StatusTooManyRequests {
			t.Fatalf("after using the refill: got %d, want 429", got)
		}
	})
}

func TestRateLimiterDropsIdleBuckets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, h := newLimited(6, 2)
		send(h, "203.0.113.1:1000", "")
		send(h, "203.0.113.2:1000", "")
		time.Sleep(l.idleTTL)
		send(h, "203.0.113.3:1000", "")
		if len(l.buckets) != 1 {
			t.Fatalf("got %d buckets, want 1", len(l.buckets))
		}
	})
}

func TestClientKey(t *testing.T) {
	tests := []struct {
		name, remote, forwarded, want string
	}{
		{"direct", "203.0.113.1:1000", "", "203.0.113.1"},
		{"untrusted peer cannot spoof", "203.0.113.1:1000", "198.51.100.9", "203.0.113.1"},
		{"trusted proxy", "10.0.0.1:1000", "198.51.100.9", "198.51.100.9"},
		{"forged hops are ignored", "10.0.0.1:1000", "1.2.3.4, 198.51.100.9", "198.51.100.9"},
		{"several trusted proxies", "10.0.0.1:1000", "198.51.100.9, 10.0.0.2", "198.51.100.9"},
		{"trusted proxy, no header", "10.0.0.1:1000", "", "10.0.0.1"},
		{"garbage header", "10.0.0.1:1000", "nonsense", "10.0.0.1"},
		{"ipv6 grouped by /64", "[2001:db8:1:2:3:4:5:6]:1000", "", "2001:db8:1:2::/64"},
		{"ipv4 mapped in ipv6", "[::ffff:203.0.113.1]:1000", "", "203.0.113.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			if tt.forwarded != "" {
				r.Header.Set("X-Forwarded-For", tt.forwarded)
			}
			if got := clientKey(r, proxies); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
