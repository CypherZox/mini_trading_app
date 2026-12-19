package watchlist

import "go.uber.org/fx"

// Module needs a *pgxpool.Pool, a middleware.Verifier and a *zap.Logger. It provides Service,
// which app.go can also expose as instruments.WatchlistReader (feature 002).
var Module = fx.Module("watchlist",
	fx.Provide(
		NewRepository,
		NewService,
		NewHandler,
		fx.Annotate(NewRoutes, fx.ResultTags(`group:"routes,flatten"`)),
	),
)
