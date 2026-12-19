package middleware

import (
	"crypto/rand"
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
)

// RequestID puts a new ID on every response. Client-supplied IDs are ignored.
func RequestID() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(httpx.RequestIDHeader, rand.Text())
			next.ServeHTTP(w, r)
		})
	}
}
