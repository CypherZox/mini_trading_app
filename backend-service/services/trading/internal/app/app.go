package app

import (
	"context"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/consumer"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/logger"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/postgres"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/auth"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/bars"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/config"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/health"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/instruments"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/watchlist"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/migrations"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
)

// New assembles the service. Add each feature's Module here once it is implemented.
func New() *fx.App {
	return fx.New(
		fx.Provide(
			config.Load,
			func(cfg config.Config) (*zap.Logger, error) { return logger.New(cfg.LogLevel) },
			func(cfg config.Config) httpx.ServerConfig { return httpx.ServerConfig{Addr: cfg.Addr} },
			func(cfg config.Config) postgres.Config { return postgres.Config{URL: cfg.DatabaseURL} },
			// Protected routes depend on the interface only, never on the auth package.
			func(t auth.TokenIssuer) middleware.Verifier { return t },
			func(cfg config.Config) alpaca.Client {
				return alpaca.NewClient(alpaca.Config{
					DataURL:    cfg.AlpacaDataURL,
					TradingURL: cfg.AlpacaTradingURL,
					APIKey:     cfg.AlpacaAPIKey,
					SecretKey:  cfg.AlpacaSecretKey,
				})
			},
			// The home list reads the watchlist through an interface it declares itself.
			func(s watchlist.Service) instruments.WatchlistReader { return s },
			// One Alpaca stream connection per process; Alpaca allows one per account.
			func(cfg config.Config, log *zap.Logger) alpaca.Stream {
				return alpaca.NewStream(alpaca.Config{
					StreamURL: cfg.AlpacaStreamURL,
					APIKey:    cfg.AlpacaAPIKey,
					SecretKey: cfg.AlpacaSecretKey,
				}, log)
			},
			// The stream socket checks tokens and their expiry through its own interface.
			func(t auth.TokenIssuer) prices.TokenVerifier { return t },
			func(cfg config.Config) prices.Config {
				return prices.Config{AllowedOrigins: cfg.AllowedOrigins, BackfillInterval: cfg.QuoteBackfillInterval}
			},
			// Owns every background goroutine: started with the app, stopped and awaited with it.
			consumer.NewRunner,
			newRouter,
		),
		fx.WithLogger(func(log *zap.Logger) fxevent.Logger {
			l := &fxevent.ZapLogger{Logger: log}
			l.UseLogLevel(zap.DebugLevel) // wiring details are noise at info; errors still show
			return l
		}),
		postgres.Module,
		health.Module,
		auth.Module,
		watchlist.Module,
		instruments.Module,
		bars.Module,
		prices.Module,
		// Invokes run in order, and so do the start hooks they add: the schema is
		// up to date before the server accepts its first request.
		fx.Invoke(runMigrations),
		fx.Invoke(httpx.RunServer),
	)
}

func runMigrations(lc fx.Lifecycle, cfg config.Config, log *zap.Logger) {
	lc.Append(fx.Hook{OnStart: func(ctx context.Context) error {
		if err := postgres.Migrate(ctx, cfg.DatabaseURL, migrations.FS); err != nil {
			return err
		}
		log.Info("database migrations applied")
		return nil
	}})
}
