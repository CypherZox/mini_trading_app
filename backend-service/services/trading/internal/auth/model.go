package auth

import (
	"errors"
	"time"
)

var (
	// ErrInvalidToken covers every reason an access token is refused. The reason is never
	// shown to clients, so an attacker learns nothing from the response.
	ErrInvalidToken = errors.New("invalid access token")
	// ErrInvalidRefreshToken means the refresh token is unknown or expired.
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
	// ErrRefreshTokenReused means a used or revoked refresh token came back; its family is now revoked.
	ErrRefreshTokenReused = errors.New("refresh token reused")
)

type User struct {
	ID        string
	CreatedAt time.Time
}

// RefreshToken mirrors a refresh_tokens row. Hash is SHA-256 of the token; the token itself
// is never stored.
type RefreshToken struct {
	ID        string
	UserID    string
	FamilyID  string
	Hash      []byte
	ExpiresAt time.Time
	UsedAt    *time.Time // nil until rotated
	RevokedAt *time.Time // nil until its family is revoked
}

// TokenPair is what sign-in and refresh return.
type TokenPair struct {
	AccessToken           string
	AccessTokenExpiresAt  time.Time
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
}
