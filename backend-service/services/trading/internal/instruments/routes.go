package instruments

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
)

// NewRoutes serves the home list behind the access-token check (feature 003). The list is
// per-user, so every response, including a 401, is marked no-store.
func NewRoutes(h Handler, v middleware.Verifier) []httpx.Route {
	return []httpx.Route{
		{
			Pattern: "GET /v1/instruments",
			Handler: middleware.Chain(http.HandlerFunc(h.List), middleware.NoStore, middleware.RequireAuth(v)),
		},
	}
}
