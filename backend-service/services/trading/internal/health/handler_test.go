package health_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/health"
)

func TestLive(t *testing.T) {
	w := httptest.NewRecorder()
	health.NewHandler().Live(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != http.StatusOK || w.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
}
