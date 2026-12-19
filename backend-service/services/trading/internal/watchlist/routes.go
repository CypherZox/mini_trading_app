package watchlist

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
)

// NewRoutes puts every watchlist route behind RequireAuth. NoStore runs first, so a 401 is
// marked uncacheable too.
func NewRoutes(h Handler, v middleware.Verifier) []httpx.Route {
	protect := func(f http.HandlerFunc) http.Handler {
		return middleware.Chain(f, middleware.NoStore, middleware.RequireAuth(v))
	}
	return []httpx.Route{
		{Pattern: "GET /v1/watchlist", Handler: protect(h.List)},
		{Pattern: "PUT /v1/watchlist/{symbol}", Handler: protect(h.Add)},
		{Pattern: "DELETE /v1/watchlist/{symbol}", Handler: protect(h.Remove)},
	}
}
