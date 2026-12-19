package prices

import (
	"time"

	"go.uber.org/fx"
)

// Config is this feature's settings, provided by app.go from the environment.
type Config struct {
	AllowedOrigins   []string
	BackfillInterval time.Duration
}

// Module needs an alpaca.Client, an alpaca.Stream, a TokenVerifier, a consumer.Runner, a
// Config and a *zap.Logger.
var Module = fx.Module("prices",
	fx.Provide(
		NewRepository,
		NewService,
		NewHub,
		func(c Config) HandlerConfig { return HandlerConfig{AllowedOrigins: c.AllowedOrigins} },
		NewHandler,
		fx.Annotate(NewRoutes, fx.ResultTags(`group:"routes,flatten"`)),
	),
	fx.Invoke(start), // consumer.go
)
