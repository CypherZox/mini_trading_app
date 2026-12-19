package auth

//go:generate go tool mockgen -source=token.go -destination=mocks/token_mock.go -package=mocks

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	tokenIssuerName = "sarwa-mini-trading"
	tokenAudience   = "mini-trading-app"
	clockLeeway     = 30 * time.Second
)

// TokenIssuer issues and checks access tokens. Verify satisfies middleware.Verifier.
type TokenIssuer interface {
	Issue(userID string) (token string, expiresAt time.Time, err error)
	// Verify returns the token's user ID, or ErrInvalidToken whatever the reason.
	Verify(token string) (userID string, err error)
}

type tokenIssuer struct {
	key    []byte
	kid    string
	ttl    time.Duration
	parser *jwt.Parser
}

func NewTokenIssuer(key []byte, accessTTL time.Duration) TokenIssuer {
	sum := sha256.Sum256(key)
	return &tokenIssuer{
		key: key,
		// Derived from the key, so changing the key changes the ID with no extra setting.
		kid: base64.RawURLEncoding.EncodeToString(sum[:8]),
		ttl: accessTTL,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), // also rejects "none"
			jwt.WithExpirationRequired(),
			jwt.WithIssuer(tokenIssuerName),
			jwt.WithAudience(tokenAudience),
			jwt.WithIssuedAt(),
			jwt.WithLeeway(clockLeeway),
		),
	}
}

func (i *tokenIssuer) Issue(userID string) (string, time.Time, error) {
	jti := make([]byte, 16)
	if _, err := rand.Read(jti); err != nil {
		return "", time.Time{}, fmt.Errorf("token id: %w", err)
	}

	now := time.Now()
	expiresAt := now.Add(i.ttl)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer:    tokenIssuerName,
		Audience:  jwt.ClaimStrings{tokenAudience},
		Subject:   userID,
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
		ID:        base64.RawURLEncoding.EncodeToString(jti),
	})
	token.Header["kid"] = i.kid

	signed, err := token.SignedString(i.key)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	// Report the time the claim encodes: JWT times are whole seconds.
	return signed, time.Unix(expiresAt.Unix(), 0), nil
}

func (i *tokenIssuer) Verify(token string) (string, error) {
	var claims jwt.RegisteredClaims
	_, err := i.parser.ParseWithClaims(token, &claims, func(t *jwt.Token) (any, error) {
		if kid, _ := t.Header["kid"].(string); kid != i.kid {
			return nil, errors.New("unknown key id")
		}
		return i.key, nil
	})
	if err != nil || !isUUID(claims.Subject) {
		return "", ErrInvalidToken
	}
	return claims.Subject, nil
}

// isUUID reports whether s has the canonical 8-4-4-4-12 hex form.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
				return false
			}
		}
	}
	return true
}
