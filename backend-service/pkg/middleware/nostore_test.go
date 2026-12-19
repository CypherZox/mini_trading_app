package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
)

// The header is set before the next handler runs, so errors are marked as well as successes.
func TestNoStoreMarksEveryResponse(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusBadRequest, http.StatusInternalServerError} {
		next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		w := httptest.NewRecorder()

		middleware.NoStore(next).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("status %d: got %d, Cache-Control %q; want no-store", status, w.Code, w.Header().Get("Cache-Control"))
		}
	}
}
