package prices

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
)

// NewRoutes serves the stream. It is not behind RequireAuth: browsers can't send an
// Authorization header on a WebSocket, so the token is the first message (plan exception 1).
func NewRoutes(h Handler) []httpx.Route {
	return []httpx.Route{{Pattern: "GET /v1/stream", Handler: http.HandlerFunc(h.Stream)}}
}
