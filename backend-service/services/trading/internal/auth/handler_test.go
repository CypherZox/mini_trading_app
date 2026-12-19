package auth_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/auth"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/auth/mocks"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// samplePair matches testdata/guest_ok.json.
var samplePair = auth.TokenPair{
	AccessToken:           "header.payload.signature",
	AccessTokenExpiresAt:  time.UnixMilli(1797469140059),
	RefreshToken:          "q3k1Yx9b0Rk8wq7v5H2eT6s4N1pL0oZ8mC3dF7gJ2aB",
	RefreshTokenExpiresAt: time.UnixMilli(1800060240059),
}

func limiter(burst int) middleware.RateLimiter {
	return middleware.NewRateLimiter(middleware.RateLimitConfig{PerMinute: 60, Burst: burst})
}

// newServer serves the real auth routes, middleware included, in front of a mock service.
func newServer(t *testing.T, limiters auth.Limiters) (*http.ServeMux, *mocks.MockService) {
	t.Helper()
	svc := mocks.NewMockService(gomock.NewController(t))
	mux := http.NewServeMux()
	for _, r := range auth.NewRoutes(auth.NewHandler(svc, zap.NewNop()), limiters) {
		mux.Handle(r.Pattern, r.Handler)
	}
	return mux, svc
}

func generous() auth.Limiters {
	return auth.Limiters{Guest: limiter(1000), Refresh: limiter(1000)}
}

func post(mux http.Handler, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.RemoteAddr = "203.0.113.7:4000"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func decode(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("body is not a JSON object: %v: %s", err, raw)
	}
	return v
}

func assertJSONFile(t *testing.T, got []byte, file string) {
	t.Helper()
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if g, w := decode(t, got), decode(t, want); !reflect.DeepEqual(g, w) {
		t.Errorf("body = %v\nwant %v", g, w)
	}
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	e, _ := decode(t, w.Body.Bytes())["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

// FR-052: responses from the auth routes are never cached, errors included.
func assertNoStore(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

// FR-010: sign-in returns the pair in the contract's shape.
func TestGuestReturnsTokenPair(t *testing.T) {
	mux, svc := newServer(t, generous())
	svc.EXPECT().Guest(gomock.Any()).Return(samplePair, nil)

	w := post(mux, "/v1/auth/guest", "")

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body)
	}
	assertNoStore(t, w)
	assertJSONFile(t, w.Body.Bytes(), "testdata/guest_ok.json")
}

func TestGuestAcceptsEmptyObject(t *testing.T) {
	mux, svc := newServer(t, generous())
	svc.EXPECT().Guest(gomock.Any()).Return(samplePair, nil)

	if w := post(mux, "/v1/auth/guest", "{}"); w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body)
	}
}

// FR-054: unknown fields, bodies over 4 KB and trailing data are refused before the service runs.
func TestGuestRejectsMalformedBodies(t *testing.T) {
	bodies := map[string]string{
		"unknown field": `{"userId":"0b0e6a4e-6d4c-4b8e-9a51-1f2d3c4b5a69"}`,
		"over 4 KB":     `{"pad":"` + strings.Repeat("a", 4096) + `"}`,
		"trailing data": `{} {}`,
		"not JSON":      `hello`,
		"not an object": `[]`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			mux, _ := newServer(t, generous()) // the mock fails the test if Guest is called

			w := post(mux, "/v1/auth/guest", body)

			if w.Code != http.StatusBadRequest || errorCode(t, w) != "invalid_request" {
				t.Fatalf("got %d %q, want 400 invalid_request: %s", w.Code, errorCode(t, w), w.Body)
			}
			assertNoStore(t, w)
		})
	}
}

// FR-050: a failure is a general error that reveals nothing.
func TestGuestServiceErrorIsInternal(t *testing.T) {
	mux, svc := newServer(t, generous())
	svc.EXPECT().Guest(gomock.Any()).Return(auth.TokenPair{}, errors.New("dial tcp 10.0.0.5:5432: connection refused"))

	w := post(mux, "/v1/auth/guest", "")

	if w.Code != http.StatusInternalServerError || errorCode(t, w) != "internal" {
		t.Fatalf("got %d %q, want 500 internal", w.Code, errorCode(t, w))
	}
	if strings.Contains(w.Body.String(), "5432") || strings.Contains(w.Body.String(), "refused") {
		t.Errorf("body leaks the error: %s", w.Body)
	}
	assertNoStore(t, w)
}

const clientRefresh = "q3k1Yx9b0Rk8wq7v5H2eT6s4N1pL0oZ8mC3dF7gJ2aB"

// FR-010, FR-030: refresh returns a new pair in the contract's shape.
func TestRefreshReturnsTokenPair(t *testing.T) {
	mux, svc := newServer(t, generous())
	svc.EXPECT().Refresh(gomock.Any(), clientRefresh).Return(samplePair, nil)

	w := post(mux, "/v1/auth/refresh", `{"refreshToken":"`+clientRefresh+`"}`)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body)
	}
	assertNoStore(t, w)
	assertJSONFile(t, w.Body.Bytes(), "testdata/refresh_ok.json")
}

// FR-054: the body must carry a refresh token and nothing else.
func TestRefreshRejectsInvalidBodies(t *testing.T) {
	bodies := map[string]string{
		"empty body":    ``,
		"no token":      `{}`,
		"empty token":   `{"refreshToken":""}`,
		"unknown field": `{"refreshToken":"` + clientRefresh + `","userId":"x"}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			mux, _ := newServer(t, generous()) // the mock fails the test if Refresh is called

			w := post(mux, "/v1/auth/refresh", body)

			if w.Code != http.StatusBadRequest || errorCode(t, w) != "invalid_request" {
				t.Fatalf("got %d %q, want 400 invalid_request", w.Code, errorCode(t, w))
			}
			assertNoStore(t, w)
		})
	}
}

// FR-031: an unknown or expired token tells the app to sign in again.
func TestRefreshInvalidTokenIs401(t *testing.T) {
	mux, svc := newServer(t, generous())
	svc.EXPECT().Refresh(gomock.Any(), clientRefresh).Return(auth.TokenPair{}, auth.ErrInvalidRefreshToken)

	w := post(mux, "/v1/auth/refresh", `{"refreshToken":"`+clientRefresh+`"}`)

	if w.Code != http.StatusUnauthorized || errorCode(t, w) != "invalid_refresh_token" {
		t.Fatalf("got %d %q, want 401 invalid_refresh_token", w.Code, errorCode(t, w))
	}
	assertNoStore(t, w)
}

// FR-053: refresh has its own per-client budget, separate from sign-in (research R8).
func TestRefreshRateLimitIsSeparateFromGuest(t *testing.T) {
	mux, svc := newServer(t, auth.Limiters{Guest: limiter(1000), Refresh: limiter(1)})
	svc.EXPECT().Refresh(gomock.Any(), gomock.Any()).Return(samplePair, nil).Times(1)
	svc.EXPECT().Guest(gomock.Any()).Return(samplePair, nil).Times(1)
	body := `{"refreshToken":"` + clientRefresh + `"}`

	if w := post(mux, "/v1/auth/refresh", body); w.Code != http.StatusOK {
		t.Fatalf("first refresh: %d", w.Code)
	}
	if w := post(mux, "/v1/auth/refresh", body); w.Code != http.StatusTooManyRequests {
		t.Fatalf("second refresh: %d, want 429", w.Code)
	}
	if w := post(mux, "/v1/auth/guest", ""); w.Code != http.StatusOK {
		t.Fatalf("guest after refresh limit: %d, want 200 (separate budget)", w.Code)
	}
}

// FR-032: reuse is refused with its own code, so the app knows the session was ended.
func TestRefreshReusedTokenIs401(t *testing.T) {
	mux, svc := newServer(t, generous())
	svc.EXPECT().Refresh(gomock.Any(), clientRefresh).Return(auth.TokenPair{}, auth.ErrRefreshTokenReused)

	w := post(mux, "/v1/auth/refresh", `{"refreshToken":"`+clientRefresh+`"}`)

	if w.Code != http.StatusUnauthorized || errorCode(t, w) != "refresh_token_reused" {
		t.Fatalf("got %d %q, want 401 refresh_token_reused", w.Code, errorCode(t, w))
	}
	assertNoStore(t, w)
}

// FR-040, FR-041: logout answers 204 with no body whether or not the token was found; the
// service decides, and the handler can't tell the difference.
func TestLogoutIs204(t *testing.T) {
	mux, svc := newServer(t, generous())
	svc.EXPECT().Logout(gomock.Any(), clientRefresh).Return(nil)

	w := post(mux, "/v1/auth/logout", `{"refreshToken":"`+clientRefresh+`"}`)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", w.Code)
	}
	if w.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", w.Body.String())
	}
	assertNoStore(t, w)
}

func TestLogoutRejectsInvalidBodies(t *testing.T) {
	bodies := map[string]string{
		"empty":            ``,
		"missing token":    `{}`,
		"empty token":      `{"refreshToken":""}`,
		"unknown field":    `{"refreshToken":"` + clientRefresh + `","userId":"x"}`,
		"malformed":        `{"refreshToken":`,
		"trailing content": `{"refreshToken":"` + clientRefresh + `"} {}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			mux, _ := newServer(t, generous()) // the mock fails the test if Logout is called
			w := post(mux, "/v1/auth/logout", body)
			if w.Code != http.StatusBadRequest || errorCode(t, w) != "invalid_request" {
				t.Fatalf("got %d %q, want 400 invalid_request", w.Code, errorCode(t, w))
			}
			assertNoStore(t, w)
		})
	}
}

func TestLogoutServiceErrorIsInternal(t *testing.T) {
	mux, svc := newServer(t, generous())
	svc.EXPECT().Logout(gomock.Any(), clientRefresh).Return(errors.New("logout: connection reset"))

	w := post(mux, "/v1/auth/logout", `{"refreshToken":"`+clientRefresh+`"}`)

	if w.Code != http.StatusInternalServerError || errorCode(t, w) != "internal" {
		t.Fatalf("got %d %q, want 500 internal", w.Code, errorCode(t, w))
	}
	assertNoStore(t, w)
}

// FR-053: logout spends the refresh budget, so a loop can't alternate the two to double it.
func TestLogoutSharesRefreshRateLimit(t *testing.T) {
	mux, svc := newServer(t, auth.Limiters{Guest: limiter(1000), Refresh: limiter(1)})
	svc.EXPECT().Refresh(gomock.Any(), gomock.Any()).Return(samplePair, nil).Times(1)
	body := `{"refreshToken":"` + clientRefresh + `"}`

	if w := post(mux, "/v1/auth/refresh", body); w.Code != http.StatusOK {
		t.Fatalf("refresh: %d", w.Code)
	}
	w := post(mux, "/v1/auth/logout", body)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("logout after refresh: %d, want 429 (shared budget)", w.Code)
	}
	assertNoStore(t, w)
}
