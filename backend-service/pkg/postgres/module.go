package postgres

import "go.uber.org/fx"

// Module provides *pgxpool.Pool. The app must provide a Config.
var Module = fx.Module("postgres", fx.Provide(NewPool))
