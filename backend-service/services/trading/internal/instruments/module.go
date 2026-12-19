package instruments

import (
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Module needs an alpaca.Client, a WatchlistReader, a middleware.Verifier and a *zap.Logger;
// app.go provides the first two.
var Module = fx.Module("instruments",
	fx.Provide(
		NewRankingRepository,
		NewService,
		newHandler,
		fx.Annotate(NewRoutes, fx.ResultTags(`group:"routes,flatten"`)),
	),
)

// newHandler reads the signed-in user the way RequireAuth stores it.
func newHandler(svc Service, log *zap.Logger) Handler {
	return NewHandler(svc, middleware.UserID, log)
}
