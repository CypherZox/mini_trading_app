package middleware

import "net/http"

type Middleware func(http.Handler) http.Handler

// Chain wraps h so that middlewares run in the order they are listed.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}
