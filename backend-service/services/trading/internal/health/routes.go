package health

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
)

func NewRoutes(h Handler) []httpx.Route {
	return []httpx.Route{
		{Pattern: "GET /healthz", Handler: http.HandlerFunc(h.Live)},
	}
}
