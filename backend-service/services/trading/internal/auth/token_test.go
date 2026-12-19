package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/auth"
	"github.com/golang-jwt/jwt/v5"
)

const (
	testUserID = "0b0e6a4e-6d4c-4b8e-9a51-1f2d3c4b5a69"
	accessTTL  = 15 * time.Minute
)

// newKey makes a throwaway signing key for one test; no real key is ever used.
func newKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		t.Fatal(err)
	}
	return k
}

func kidFor(key []byte) string {
	sum := sha256.Sum256(key)
	return base64.RawURLEncoding.EncodeToString(sum[:8])
}

// validClaims are the claims a correct token carries, issued now.
func validClaims() jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"iss": "sarwa-mini-trading",
		"aud": []string{"mini-trading-app"},
		"sub": testUserID,
		"iat": now.Unix(),
		"nbf": now.Unix(),
		"exp": now.Add(accessTTL).Unix(),
		"jti": "test-jti",
	}
}

// sign builds a token by hand, so hostile tokens never depend on the issuer under test.
func sign(t *testing.T, method jwt.SigningMethod, key any, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(method, claims)
	tok.Header["kid"] = kid
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func decodeSegment(t *testing.T, token string, i int) map[string]any {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[i])
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIssueVerifyRoundTrip(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		key := newKey(t)
		issuer := auth.NewTokenIssuer(key, accessTTL)

		token, expiresAt, err := issuer.Issue(testUserID)
		if err != nil {
			t.Fatalf("Issue: %v", err)
		}
		if want := time.Now().Add(accessTTL); !expiresAt.Equal(want) {
			t.Errorf("expiresAt = %v, want %v", expiresAt, want)
		}

		got, err := issuer.Verify(token)
		if err != nil {
			t.Fatalf("Verify: %v", err)
		}
		if got != testUserID {
			t.Errorf("user ID = %q, want %q", got, testUserID)
		}

		header := decodeSegment(t, token, 0)
		if header["alg"] != "HS256" || header["kid"] != kidFor(key) {
			t.Errorf("header = %v, want alg HS256 and kid %s", header, kidFor(key))
		}

		claims := decodeSegment(t, token, 1)
		keys := slices.Sorted(maps.Keys(claims))
		if want := []string{"aud", "exp", "iat", "iss", "jti", "nbf", "sub"}; !slices.Equal(keys, want) {
			t.Errorf("claims = %v, want exactly %v (no personal data)", keys, want)
		}
		if claims["iss"] != "sarwa-mini-trading" || claims["sub"] != testUserID {
			t.Errorf("iss/sub = %v/%v", claims["iss"], claims["sub"])
		}
		if aud, _ := json.Marshal(claims["aud"]); string(aud) != `["mini-trading-app"]` {
			t.Errorf("aud = %s", aud)
		}
		if exp, iat := claims["exp"].(float64), claims["iat"].(float64); exp-iat != accessTTL.Seconds() {
			t.Errorf("exp - iat = %v s, want %v s", exp-iat, accessTTL.Seconds())
		}
		if claims["nbf"] != claims["iat"] || claims["jti"] == "" {
			t.Errorf("nbf = %v, iat = %v, jti = %v", claims["nbf"], claims["iat"], claims["jti"])
		}
	})
}

func TestVerifyLeeway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		issuer := auth.NewTokenIssuer(newKey(t), accessTTL)
		token, _, err := issuer.Issue(testUserID)
		if err != nil {
			t.Fatal(err)
		}

		time.Sleep(accessTTL + 29*time.Second)
		if _, err := issuer.Verify(token); err != nil {
			t.Fatalf("29s after expiry: %v, want accepted within the 30s leeway", err)
		}

		time.Sleep(2 * time.Second) // 31s after expiry
		if _, err := issuer.Verify(token); !errors.Is(err, auth.ErrInvalidToken) {
			t.Fatalf("31s after expiry: err = %v, want ErrInvalidToken", err)
		}
	})
}

func TestVerifyRejects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		key := newKey(t)
		kid := kidFor(key)
		issuer := auth.NewTokenIssuer(key, accessTTL)

		rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		with := func(edit func(jwt.MapClaims)) jwt.MapClaims {
			c := validClaims()
			edit(c)
			return c
		}

		valid, _, err := issuer.Issue(testUserID)
		if err != nil {
			t.Fatal(err)
		}
		parts := strings.Split(valid, ".")
		payload := decodeSegment(t, valid, 1)
		payload["sub"] = "11111111-2222-4333-8444-555555555555"
		forged, _ := json.Marshal(payload)
		tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString(forged) + "." + parts[2]

		none, err := jwt.NewWithClaims(jwt.SigningMethodNone, validClaims()).SignedString(jwt.UnsafeAllowNoneSignatureType)
		if err != nil {
			t.Fatal(err)
		}

		cases := map[string]string{
			"alg none":         none,
			"HS384":            sign(t, jwt.SigningMethodHS384, key, kid, validClaims()),
			"RS256":            sign(t, jwt.SigningMethodRS256, rsaKey, kid, validClaims()),
			"other key":        sign(t, jwt.SigningMethodHS256, newKey(t), kid, validClaims()),
			"wrong kid":        sign(t, jwt.SigningMethodHS256, key, "other-kid", validClaims()),
			"no kid":           sign(t, jwt.SigningMethodHS256, key, "", validClaims()),
			"wrong iss":        sign(t, jwt.SigningMethodHS256, key, kid, with(func(c jwt.MapClaims) { c["iss"] = "someone-else" })),
			"wrong aud":        sign(t, jwt.SigningMethodHS256, key, kid, with(func(c jwt.MapClaims) { c["aud"] = []string{"other-app"} })),
			"no exp":           sign(t, jwt.SigningMethodHS256, key, kid, with(func(c jwt.MapClaims) { delete(c, "exp") })),
			"nbf in 31s":       sign(t, jwt.SigningMethodHS256, key, kid, with(func(c jwt.MapClaims) { c["nbf"] = time.Now().Add(31 * time.Second).Unix() })),
			"expired 31s ago":  sign(t, jwt.SigningMethodHS256, key, kid, with(func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-31 * time.Second).Unix() })),
			"sub not a UUID":   sign(t, jwt.SigningMethodHS256, key, kid, with(func(c jwt.MapClaims) { c["sub"] = "user-1" })),
			"tampered payload": tampered,
			"empty":            "",
			"garbage":          "abc.def.ghi",
		}

		// t.Run is not allowed inside a synctest bubble, so each case names itself in its errors.
		for _, name := range slices.Sorted(maps.Keys(cases)) {
			userID, err := issuer.Verify(cases[name])
			if !errors.Is(err, auth.ErrInvalidToken) {
				t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
			}
			if userID != "" {
				t.Errorf("%s: user ID = %q, want empty", name, userID)
			}
		}
	})
}

// Feature 001 research R9: the socket needs the token's expiry to close on time.
func TestVerifyWithExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		issuer := auth.NewTokenIssuer(newKey(t), accessTTL)
		token, expiresAt, err := issuer.Issue(testUserID)
		if err != nil {
			t.Fatal(err)
		}

		userID, gotExp, err := issuer.VerifyWithExpiry(token)
		if err != nil {
			t.Fatalf("VerifyWithExpiry: %v", err)
		}
		if userID != testUserID {
			t.Errorf("user ID = %q, want %q", userID, testUserID)
		}
		if !gotExp.Equal(expiresAt) {
			t.Errorf("expiresAt = %v, want %v (from Issue)", gotExp, expiresAt)
		}
	})
}

// Feature 001 research R9: VerifyWithExpiry refuses exactly what Verify refuses.
func TestVerifyWithExpiryRejectsLikeVerify(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		key := newKey(t)
		kid := kidFor(key)
		issuer := auth.NewTokenIssuer(key, accessTTL)
		with := func(edit func(jwt.MapClaims)) jwt.MapClaims {
			c := validClaims()
			edit(c)
			return c
		}

		cases := map[string]string{
			"wrong kid":       sign(t, jwt.SigningMethodHS256, key, "other-kid", validClaims()),
			"other key":       sign(t, jwt.SigningMethodHS256, newKey(t), kid, validClaims()),
			"expired 31s ago": sign(t, jwt.SigningMethodHS256, key, kid, with(func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-31 * time.Second).Unix() })),
			"sub not a UUID":  sign(t, jwt.SigningMethodHS256, key, kid, with(func(c jwt.MapClaims) { c["sub"] = "user-1" })),
			"empty":           "",
			"garbage":         "abc.def.ghi",
		}
		for _, name := range slices.Sorted(maps.Keys(cases)) {
			userID, exp, err := issuer.VerifyWithExpiry(cases[name])
			if !errors.Is(err, auth.ErrInvalidToken) {
				t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
			}
			if userID != "" || !exp.IsZero() {
				t.Errorf("%s: got %q, %v; want empty values", name, userID, exp)
			}
		}
	})
}
