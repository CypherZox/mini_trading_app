package bars

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
)

// NewRoutes puts the bars route behind RequireAuth. NoStore runs first, so a 401 is marked
// uncacheable too.
func NewRoutes(h Handler, v middleware.Verifier) []httpx.Route {
	return []httpx.Route{{
		Pattern: "GET /v1/instruments/{symbol}/bars",
		Handler: middleware.Chain(http.HandlerFunc(h.Bars), middleware.NoStore, middleware.RequireAuth(v)),
	}}
}
