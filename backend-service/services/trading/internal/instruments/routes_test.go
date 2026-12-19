package instruments_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/instruments"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/instruments/mocks"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

const goodToken = "good-token"

// stubVerifier accepts goodToken only, as userID.
type stubVerifier struct{}

func (stubVerifier) Verify(token string) (string, error) {
	if token == goodToken {
		return userID, nil
	}
	return "", errors.New("bad token")
}

// serveRoute sends one request through the real routes, middleware included.
func serveRoute(t *testing.T, token string, setup func(*mocks.MockService)) *httptest.ResponseRecorder {
	t.Helper()
	svc := mocks.NewMockService(gomock.NewController(t))
	if setup != nil {
		setup(svc)
	}
	mux := http.NewServeMux()
	h := instruments.NewHandler(svc, middleware.UserID, zap.NewNop())
	for _, r := range instruments.NewRoutes(h, stubVerifier{}) {
		mux.Handle(r.Pattern, r.Handler)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/instruments", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// The home list is per-user data: no cache may keep it, whether it succeeds or is refused.
func TestRoutes_ResponsesAreNoStore(t *testing.T) {
	cases := []struct {
		name   string
		token  string
		setup  func(*mocks.MockService)
		status int
	}{
		{"signed in", goodToken, func(s *mocks.MockService) {
			s.EXPECT().HomeList(gomock.Any(), userID).Return(instruments.List{}, nil)
		}, http.StatusOK},
		{"no token", "", nil, http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := serveRoute(t, c.token, c.setup)

			if rec.Code != c.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, c.status, rec.Body)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}
