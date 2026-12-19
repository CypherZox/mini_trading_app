package auth

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
)

// Limiters keeps sign-in and refresh budgets apart, so a busy refresh loop can't block sign-in.
type Limiters struct {
	Guest   middleware.RateLimiter
	Refresh middleware.RateLimiter
}

func NewRoutes(h Handler, l Limiters) []httpx.Route {
	return []httpx.Route{
		{
			Pattern: "POST /v1/auth/guest",
			// NoStore runs first, so even a 429 from the limiter is marked uncacheable.
			Handler: middleware.Chain(http.HandlerFunc(h.CreateGuest), middleware.NoStore, l.Guest.Limit),
		},
		{
			Pattern: "POST /v1/auth/refresh",
			Handler: middleware.Chain(http.HandlerFunc(h.Refresh), middleware.NoStore, l.Refresh.Limit),
		},
		{
			Pattern: "POST /v1/auth/logout",
			// Shares the refresh budget: both take a refresh token, so one limit covers both.
			Handler: middleware.Chain(http.HandlerFunc(h.Logout), middleware.NoStore, l.Refresh.Limit),
		},
	}
}
