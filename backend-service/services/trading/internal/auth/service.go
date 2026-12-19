package auth

//go:generate go tool mockgen -source=service.go -destination=mocks/service_mock.go -package=mocks

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"

	"go.uber.org/zap"
)

// refreshTokenBytes is the refresh token's randomness: 256 bits, so it can't be guessed.
const refreshTokenBytes = 32

type Service interface {
	// Guest finds or creates the app's single user and starts a new session for it.
	Guest(ctx context.Context) (TokenPair, error)
	// Refresh swaps a valid refresh token for a new pair in the same session. It returns
	// ErrInvalidRefreshToken for an unknown or expired token, and ErrRefreshTokenReused for
	// one that was already used or revoked.
	Refresh(ctx context.Context, refreshToken string) (TokenPair, error)
	// Logout ends the session the refresh token belongs to. It returns nil whether or not the
	// token was known, valid or already revoked (FR-041); only a database failure is an error.
	Logout(ctx context.Context, refreshToken string) error
}

type service struct {
	repo       Repository
	tokens     TokenIssuer
	refreshTTL time.Duration
	log        *zap.Logger
}

func NewService(repo Repository, tokens TokenIssuer, refreshTTL time.Duration, log *zap.Logger) Service {
	return &service{repo: repo, tokens: tokens, refreshTTL: refreshTTL, log: log}
}

func (s *service) Guest(ctx context.Context) (TokenPair, error) {
	refresh, hash, err := newRefreshToken()
	if err != nil {
		return TokenPair{}, err
	}
	familyID, err := newUUID()
	if err != nil {
		return TokenPair{}, err
	}
	refreshExpiresAt := time.Now().Add(s.refreshTTL)

	var user User
	err = s.repo.InTx(ctx, func(tx Tx) error {
		// The lock makes concurrent first sign-ins wait here, so only one creates the user.
		if err := tx.LockSingleUser(ctx); err != nil {
			return err
		}
		u, found, err := tx.FirstUser(ctx)
		if err != nil {
			return err
		}
		if !found {
			if u, err = tx.CreateUser(ctx); err != nil {
				return err
			}
		}
		user = u
		return tx.InsertRefreshToken(ctx, RefreshToken{
			UserID:    u.ID,
			FamilyID:  familyID,
			Hash:      hash,
			ExpiresAt: refreshExpiresAt,
		})
	})
	if err != nil {
		return TokenPair{}, fmt.Errorf("guest sign-in: %w", err)
	}

	// Issued only after the commit, so a client never holds a token for a session that wasn't saved.
	access, accessExpiresAt, err := s.tokens.Issue(user.ID)
	if err != nil {
		return TokenPair{}, fmt.Errorf("guest sign-in: %w", err)
	}

	s.log.Info("guest signed in", zap.String("user_id", user.ID), zap.String("family_id", familyID))
	return TokenPair{
		AccessToken:           access,
		AccessTokenExpiresAt:  accessExpiresAt,
		RefreshToken:          refresh,
		RefreshTokenExpiresAt: refreshExpiresAt,
	}, nil
}

func (s *service) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	next, nextHash, err := newRefreshToken()
	if err != nil {
		return TokenPair{}, err
	}
	now := time.Now()
	nextExpiresAt := now.Add(s.refreshTTL)

	// outcome is decided inside the transaction but returned after it: on reuse the callback
	// returns nil so the revocation commits, even though the request is refused (research R6).
	var (
		outcome error
		current RefreshToken
	)
	err = s.repo.InTx(ctx, func(tx Tx) error {
		rt, found, err := tx.FindRefreshTokenForUpdate(ctx, hashToken(refreshToken))
		if err != nil {
			return err
		}
		// Expired is checked before used: an old token is simply refused, nothing is revoked.
		if !found || !now.Before(rt.ExpiresAt) {
			outcome = ErrInvalidRefreshToken
			return nil
		}
		if rt.UsedAt != nil || rt.RevokedAt != nil {
			// A token presented twice may have been stolen: end that whole session.
			if err := tx.RevokeFamily(ctx, rt.FamilyID, now); err != nil {
				return err
			}
			current = rt
			outcome = ErrRefreshTokenReused
			return nil
		}
		current = rt
		if err := tx.MarkRefreshTokenUsed(ctx, rt.ID, now); err != nil {
			return err
		}
		return tx.InsertRefreshToken(ctx, RefreshToken{
			UserID:    rt.UserID,
			FamilyID:  rt.FamilyID,
			Hash:      nextHash,
			ExpiresAt: nextExpiresAt,
		})
	})
	if err != nil {
		return TokenPair{}, fmt.Errorf("refresh: %w", err)
	}
	if outcome == ErrRefreshTokenReused {
		s.log.Warn("refresh token reused; session revoked",
			zap.String("user_id", current.UserID), zap.String("family_id", current.FamilyID))
	}
	if outcome != nil {
		return TokenPair{}, outcome
	}

	access, accessExpiresAt, err := s.tokens.Issue(current.UserID)
	if err != nil {
		return TokenPair{}, fmt.Errorf("refresh: %w", err)
	}
	s.log.Info("tokens refreshed", zap.String("user_id", current.UserID), zap.String("family_id", current.FamilyID))
	return TokenPair{
		AccessToken:           access,
		AccessTokenExpiresAt:  accessExpiresAt,
		RefreshToken:          next,
		RefreshTokenExpiresAt: nextExpiresAt,
	}, nil
}

func (s *service) Logout(ctx context.Context, refreshToken string) error {
	now := time.Now()
	var (
		found    bool
		familyID string
	)
	err := s.repo.InTx(ctx, func(tx Tx) error {
		rt, ok, err := tx.FindRefreshTokenForUpdate(ctx, hashToken(refreshToken))
		if err != nil || !ok {
			return err
		}
		// Expired, used or revoked tokens are revoked too: harmless, and the answer stays the same.
		found, familyID = true, rt.FamilyID
		return tx.RevokeFamily(ctx, rt.FamilyID, now)
	})
	if err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	if found {
		s.log.Info("signed out", zap.String("family_id", familyID))
	}
	return nil
}

// newRefreshToken returns a random opaque token and the SHA-256 hash that is stored instead of it.
func newRefreshToken() (token string, hash []byte, err error) {
	b := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("refresh token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// newUUID returns a random version 4 UUID (RFC 9562) for a token family.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("family id: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 9562 variant
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}
