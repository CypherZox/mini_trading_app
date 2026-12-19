package middleware

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"go.uber.org/zap"
)

// Recover turns a panic into a logged 500 response.
func Recover(log *zap.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if v == http.ErrAbortHandler { // net/http's own signal to drop the connection
					panic(v)
				}
				log.Error("panic recovered",
					zap.Any("panic", v),
					zap.String("request_id", w.Header().Get(httpx.RequestIDHeader)),
					zap.Stack("stack"),
				)
				httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			}()
			next.ServeHTTP(w, r)
		})
	}
}
