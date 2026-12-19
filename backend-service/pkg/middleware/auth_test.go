package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
)

const (
	goodToken  = "good.token.value"
	verifiedID = "0b0e6a4e-6d4c-4b8e-9a51-1f2d3c4b5a69"
)

// stubVerifier accepts goodToken only, and records what it was asked to verify.
type stubVerifier struct{ seen []string }

func (s *stubVerifier) Verify(token string) (string, error) {
	s.seen = append(s.seen, token)
	if token == goodToken {
		return verifiedID, nil
	}
	return "", errors.New("bad token")
}

// serve runs one request through RequireAuth and reports whether the next handler ran, and
// which user it saw.
func serve(t *testing.T, r *http.Request) (w *httptest.ResponseRecorder, ran bool, userID string) {
	t.Helper()
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		ran = true
		userID, _ = middleware.UserID(r.Context())
	})
	w = httptest.NewRecorder()
	middleware.RequireAuth(&stubVerifier{})(next).ServeHTTP(w, r)
	return w, ran, userID
}

func request(authorization ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/v1/instruments", nil)
	for _, a := range authorization {
		r.Header.Add("Authorization", a)
	}
	return r
}

// FR-020, FR-021: anything but exactly one valid Bearer token is refused the same way.
func TestRequireAuthRefuses(t *testing.T) {
	cases := []struct {
		name          string
		req           *http.Request
		wantChallenge string
	}{
		{"no header", request(), `Bearer`},
		{"basic scheme", request("Basic dXNlcjpwYXNz"), `Bearer error="invalid_token"`},
		{"bearer without token", request("Bearer "), `Bearer error="invalid_token"`},
		{"scheme only", request("Bearer"), `Bearer error="invalid_token"`},
		{"two headers", request("Bearer "+goodToken, "Bearer "+goodToken), `Bearer error="invalid_token"`},
		{"verifier refuses", request("Bearer bad.token.value"), `Bearer error="invalid_token"`},
	}

	var firstMessage string
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, ran, _ := serve(t, tc.req)

			if ran {
				t.Fatal("next handler ran")
			}
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", w.Code)
			}
			if got := w.Header().Get("WWW-Authenticate"); got != tc.wantChallenge {
				t.Errorf("WWW-Authenticate = %q, want %q", got, tc.wantChallenge)
			}
			var body struct {
				Error struct{ Code, Message string } `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("body is not the shared error shape: %s", w.Body)
			}
			if body.Error.Code != "unauthorized" {
				t.Errorf("code = %q, want unauthorized", body.Error.Code)
			}
			// The message never reveals which check failed.
			if firstMessage == "" {
				firstMessage = body.Error.Message
			} else if body.Error.Message != firstMessage {
				t.Errorf("message %q differs from %q", body.Error.Message, firstMessage)
			}
		})
	}
}

func TestRequireAuthAcceptsValidToken(t *testing.T) {
	for _, scheme := range []string{"Bearer", "bearer", "BEARER"} {
		t.Run(scheme, func(t *testing.T) {
			w, ran, userID := serve(t, request(scheme+" "+goodToken))

			if !ran || w.Code != http.StatusOK {
				t.Fatalf("ran = %v, status = %d; want the next handler to run", ran, w.Code)
			}
			if userID != verifiedID {
				t.Errorf("UserID = %q, want %q", userID, verifiedID)
			}
		})
	}
}

// FR-022: the user comes only from the verified token, never from the URL.
func TestRequireAuthIgnoresUserIDInQuery(t *testing.T) {
	r := request("Bearer " + goodToken)
	q := r.URL.Query()
	q.Set("userId", "11111111-2222-4333-8444-555555555555")
	r.URL.RawQuery = q.Encode()

	_, ran, userID := serve(t, r)

	if !ran || userID != verifiedID {
		t.Fatalf("ran = %v, user = %q; want %q from the token", ran, userID, verifiedID)
	}
}

func TestUserIDOnPlainContext(t *testing.T) {
	if id, ok := middleware.UserID(context.Background()); ok || id != "" {
		t.Fatalf("UserID = %q, %v; want empty, false", id, ok)
	}
}
