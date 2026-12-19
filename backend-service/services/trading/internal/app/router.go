package app

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type routerParams struct {
	fx.In

	Routes []httpx.Route `group:"routes"`
	Log    *zap.Logger
}

// newRouter mounts every feature's routes behind the middleware that applies to all of them.
func newRouter(p routerParams) http.Handler {
	mux := http.NewServeMux()
	for _, r := range p.Routes {
		mux.Handle(r.Pattern, r.Handler)
	}
	return middleware.Chain(mux,
		middleware.RequestID(),
		middleware.Logging(p.Log),
		middleware.Recover(p.Log),
	)
}
