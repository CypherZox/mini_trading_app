package auth

import (
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/config"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Module needs a *pgxpool.Pool and config.Config. It provides TokenIssuer, which app.go also
// exposes as middleware.Verifier for protected routes.
var Module = fx.Module("auth",
	fx.Provide(
		// Private, so another feature can't share these rate-limit counts by accident.
		fx.Private,
		newLimiters,
	),
	fx.Provide(
		NewRepository,
		newTokenIssuer,
		newService,
		NewHandler,
		fx.Annotate(NewRoutes, fx.ResultTags(`group:"routes,flatten"`)),
	),
)

// The constructors below only pick values out of the config, so the feature's own
// constructors stay free of the config package.

func newTokenIssuer(cfg config.Config) TokenIssuer {
	return NewTokenIssuer(cfg.JWTSigningKey, cfg.AccessTokenTTL)
}

func newService(repo Repository, tokens TokenIssuer, cfg config.Config, log *zap.Logger) Service {
	return NewService(repo, tokens, cfg.RefreshTokenTTL, log)
}

func newLimiters(cfg config.Config) Limiters {
	return Limiters{
		Guest: middleware.NewRateLimiter(middleware.RateLimitConfig{
			PerMinute:      cfg.GuestRatePerMinute,
			Burst:          cfg.GuestRateBurst,
			TrustedProxies: cfg.TrustedProxies,
		}),
		Refresh: middleware.NewRateLimiter(middleware.RateLimitConfig{
			PerMinute:      cfg.RefreshRatePerMinute,
			Burst:          cfg.RefreshRateBurst,
			TrustedProxies: cfg.TrustedProxies,
		}),
	}
}
