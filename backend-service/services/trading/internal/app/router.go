package app

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/config"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type routerParams struct {
	fx.In

	Routes []httpx.Route `group:"routes"`
	Log    *zap.Logger
	Cfg    config.Config
}

// newRouter mounts every feature's routes behind the middleware that applies to all of them.
func newRouter(p routerParams) http.Handler {
	mux := http.NewServeMux()
	for _, r := range p.Routes {
		mux.Handle(r.Pattern, r.Handler)
	}
	// CORS sits after RequestID and before the mux so every response, including
	// 401/429/503 and preflights, can carry CORS headers. Preflights must not
	// reach the mux: its "GET /…" patterns would answer OPTIONS with 405.
	return middleware.Chain(mux,
		middleware.RequestID(),
		middleware.Logging(p.Log),
		middleware.Recover(p.Log),
		middleware.CORS(p.Cfg.AllowedOrigins),
	)
}
