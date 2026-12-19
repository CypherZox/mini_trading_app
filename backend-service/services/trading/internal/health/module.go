package health

import "go.uber.org/fx"

var Module = fx.Module("health",
	fx.Provide(
		NewHandler,
		fx.Annotate(NewRoutes, fx.ResultTags(`group:"routes,flatten"`)),
	),
)
