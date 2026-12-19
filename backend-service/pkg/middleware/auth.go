package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
)

// Verifier checks an access token and returns its user ID. The auth feature provides it;
// this package only depends on the interface.
type Verifier interface {
	Verify(token string) (userID string, err error)
}

// userIDKey is unexported, so no other package can set or overwrite the user in a context.
type userIDKey struct{}

// RequireAuth lets a request through only with exactly one valid "Bearer <token>" header,
// and puts the token's user ID in the request context. Every failure gets the same answer.
func RequireAuth(v Verifier) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			values := r.Header.Values("Authorization")
			if len(values) == 0 {
				unauthorized(w, "Bearer")
				return
			}
			token, ok := bearerToken(values)
			if !ok {
				unauthorized(w, `Bearer error="invalid_token"`)
				return
			}
			userID, err := v.Verify(token)
			if err != nil {
				unauthorized(w, `Bearer error="invalid_token"`)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userIDKey{}, userID)))
		})
	}
}

// UserID returns the verified user of the request. It is the only source of identity (FR-022).
func UserID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(userIDKey{}).(string)
	return id, ok && id != ""
}

func bearerToken(values []string) (string, bool) {
	if len(values) != 1 {
		return "", false
	}
	scheme, token, found := strings.Cut(values[0], " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

func unauthorized(w http.ResponseWriter, challenge string) {
	w.Header().Set("WWW-Authenticate", challenge)
	httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "Sign in again.")
}
