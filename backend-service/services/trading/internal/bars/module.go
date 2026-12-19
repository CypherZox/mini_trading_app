package bars

import "go.uber.org/fx"

// Module needs an alpaca.Client, a middleware.Verifier and a *zap.Logger. Its caches live in
// the repository and calendar values, one of each per process.
var Module = fx.Module("bars",
	fx.Provide(
		NewCalendar,
		NewRepository,
		NewService,
		NewHandler,
		fx.Annotate(NewRoutes, fx.ResultTags(`group:"routes,flatten"`)),
	),
)
