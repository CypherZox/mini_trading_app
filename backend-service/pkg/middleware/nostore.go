package middleware

import "net/http"

// NoStore marks every response, errors included, as never to be cached. Put it before
// middleware that can answer early (rate limits, auth), so those answers are marked too.
func NoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
