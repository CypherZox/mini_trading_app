package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

var corsOrigins = []string{"mini-trading.vercel.app", "*.vercel.app", "localhost:8081"}

func corsHandler(next http.Handler) http.Handler {
	return CORS(corsOrigins)(next)
}

func okHandler(called *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*called = true
		w.WriteHeader(http.StatusOK)
	})
}

func corsRequest(method, origin string, preflight bool) *http.Request {
	r := httptest.NewRequest(method, "/v1/instruments", nil)
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if preflight {
		r.Header.Set("Access-Control-Request-Method", "GET")
	}
	return r
}

func hasCORSHeaders(h http.Header) bool {
	return h.Get("Access-Control-Allow-Origin") != "" ||
		h.Get("Access-Control-Allow-Methods") != "" ||
		h.Get("Access-Control-Allow-Headers") != "" ||
		h.Get("Access-Control-Allow-Credentials") != "" ||
		h.Get("Access-Control-Expose-Headers") != "" ||
		h.Get("Access-Control-Max-Age") != ""
}

func TestCORS(t *testing.T) {
	const (
		exactOrigin    = "https://mini-trading.vercel.app"
		wildcardOrigin = "https://preview.vercel.app"
		localOrigin    = "http://localhost:8081"
		deniedOrigin   = "https://evil.example"
	)

	tests := []struct {
		name           string
		method         string
		origin         string
		preflight      bool
		nextStatus     int
		wantStatus     int
		wantNext       bool
		wantAllow      string
		wantPreflight  bool
		wantNoCORS     bool
		wantVaryExpose bool
	}{
		{
			name:       "no Origin",
			method:     http.MethodGet,
			wantStatus: http.StatusOK,
			wantNext:   true,
			wantNoCORS: true,
		},
		{
			name:           "allowed exact",
			method:         http.MethodGet,
			origin:         exactOrigin,
			wantStatus:     http.StatusOK,
			wantNext:       true,
			wantAllow:      exactOrigin,
			wantVaryExpose: true,
		},
		{
			name:           "allowed exact is case-insensitive",
			method:         http.MethodGet,
			origin:         "https://Mini-Trading.Vercel.App",
			wantStatus:     http.StatusOK,
			wantNext:       true,
			wantAllow:      "https://Mini-Trading.Vercel.App",
			wantVaryExpose: true,
		},
		{
			name:           "allowed wildcard",
			method:         http.MethodGet,
			origin:         wildcardOrigin,
			wantStatus:     http.StatusOK,
			wantNext:       true,
			wantAllow:      wildcardOrigin,
			wantVaryExpose: true,
		},
		{
			name:           "allowed localhost with port",
			method:         http.MethodGet,
			origin:         localOrigin,
			wantStatus:     http.StatusOK,
			wantNext:       true,
			wantAllow:      localOrigin,
			wantVaryExpose: true,
		},
		{
			name:       "disallowed",
			method:     http.MethodGet,
			origin:     deniedOrigin,
			wantStatus: http.StatusOK,
			wantNext:   true,
			wantNoCORS: true,
		},
		{
			name:           "preflight allowed",
			method:         http.MethodOptions,
			origin:         exactOrigin,
			preflight:      true,
			wantStatus:     http.StatusNoContent,
			wantNext:       false,
			wantAllow:      exactOrigin,
			wantPreflight:  true,
			wantVaryExpose: true,
		},
		{
			name:       "preflight disallowed",
			method:     http.MethodOptions,
			origin:     deniedOrigin,
			preflight:  true,
			wantStatus: http.StatusNoContent,
			wantNext:   false,
			wantNoCORS: true,
		},
		{
			name:           "Vary and Expose on a normal response",
			method:         http.MethodGet,
			origin:         exactOrigin,
			wantStatus:     http.StatusOK,
			wantNext:       true,
			wantAllow:      exactOrigin,
			wantVaryExpose: true,
		},
		{
			name:           "error response from next still gets CORS headers",
			method:         http.MethodGet,
			origin:         exactOrigin,
			nextStatus:     http.StatusUnauthorized,
			wantStatus:     http.StatusUnauthorized,
			wantNext:       true,
			wantAllow:      exactOrigin,
			wantVaryExpose: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			status := tt.nextStatus
			if status == 0 {
				status = http.StatusOK
			}
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(status)
			})
			w := httptest.NewRecorder()
			corsHandler(next).ServeHTTP(w, corsRequest(tt.method, tt.origin, tt.preflight))

			if called != tt.wantNext {
				t.Errorf("next called = %v, want %v", called, tt.wantNext)
			}
			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if tt.wantNoCORS {
				if hasCORSHeaders(w.Header()) {
					t.Errorf("got CORS headers %v, want none", w.Header())
				}
				if w.Header().Get("Vary") != "" {
					t.Errorf("Vary = %q, want empty", w.Header().Get("Vary"))
				}
			}
			if tt.wantAllow != "" {
				if got := w.Header().Get("Access-Control-Allow-Origin"); got != tt.wantAllow {
					t.Errorf("Allow-Origin = %q, want %q", got, tt.wantAllow)
				}
				if got := w.Header().Get("Access-Control-Allow-Origin"); got == "*" {
					t.Error("Allow-Origin must not be *")
				}
			}
			if tt.wantVaryExpose {
				if got := w.Header().Get("Vary"); got != "Origin" {
					t.Errorf("Vary = %q, want Origin", got)
				}
				if got := w.Header().Get("Access-Control-Expose-Headers"); got != "X-Request-ID, Retry-After" {
					t.Errorf("Expose-Headers = %q, want X-Request-ID, Retry-After", got)
				}
			}
			if tt.wantPreflight {
				if got := w.Header().Get("Access-Control-Allow-Methods"); got != "GET, POST, PUT, DELETE, OPTIONS" {
					t.Errorf("Allow-Methods = %q", got)
				}
				if got := w.Header().Get("Access-Control-Allow-Headers"); got != "Authorization, Content-Type" {
					t.Errorf("Allow-Headers = %q", got)
				}
				if got := w.Header().Get("Access-Control-Max-Age"); got != "600" {
					t.Errorf("Max-Age = %q, want 600", got)
				}
			}
			if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
				t.Errorf("Allow-Credentials = %q, want empty", got)
			}
		})
	}
}

func TestCORSNeverForbidsDisallowedOrigin(t *testing.T) {
	called := false
	w := httptest.NewRecorder()
	corsHandler(okHandler(&called)).ServeHTTP(w, corsRequest(http.MethodGet, "https://evil.example", false))
	if !called {
		t.Fatal("next handler was not called")
	}
	if w.Code == http.StatusForbidden {
		t.Fatal("disallowed origin got 403")
	}
}
