package auth_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/auth"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/auth/mocks"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const refreshTTL = 720 * time.Hour

var (
	uuidPattern         = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	refreshTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`) // 32 bytes, unpadded base64url
)

type serviceDeps struct {
	repo   *mocks.MockRepository
	tx     *mocks.MockTx
	tokens *mocks.MockTokenIssuer
	svc    auth.Service
	// callbackErrs holds what each InTx callback returned: nil means the transaction commits.
	callbackErrs *[]error
}

// newService wires the service to mocks. Every InTx call runs its callback against tx, and
// returns whatever the callback returns, as a committed or rolled-back transaction would.
func newService(t *testing.T) serviceDeps {
	t.Helper()
	return newServiceWithLogger(t, zap.NewNop())
}

func newServiceWithLogger(t *testing.T, log *zap.Logger) serviceDeps {
	t.Helper()
	ctrl := gomock.NewController(t)
	d := serviceDeps{
		repo:         mocks.NewMockRepository(ctrl),
		tx:           mocks.NewMockTx(ctrl),
		tokens:       mocks.NewMockTokenIssuer(ctrl),
		callbackErrs: new([]error),
	}
	d.repo.EXPECT().InTx(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, fn func(auth.Tx) error) error {
			err := fn(d.tx)
			*d.callbackErrs = append(*d.callbackErrs, err)
			return err
		}).
		AnyTimes()
	d.svc = auth.NewService(d.repo, d.tokens, refreshTTL, log)
	return d
}

func hashOf(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// FR-001: the first sign-in creates the user.
func TestGuestCreatesUserWhenNoneExists(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		ctx := context.Background()
		accessExp := time.Now().Add(15 * time.Minute)

		var stored auth.RefreshToken
		gomock.InOrder(
			d.tx.EXPECT().LockSingleUser(gomock.Any()).Return(nil),
			d.tx.EXPECT().FirstUser(gomock.Any()).Return(auth.User{}, false, nil),
			d.tx.EXPECT().CreateUser(gomock.Any()).Return(auth.User{ID: testUserID}, nil),
			d.tx.EXPECT().InsertRefreshToken(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, rt auth.RefreshToken) error { stored = rt; return nil }),
			d.tokens.EXPECT().Issue(testUserID).Return("access-token", accessExp, nil),
		)

		pair, err := d.svc.Guest(ctx)
		if err != nil {
			t.Fatalf("Guest: %v", err)
		}

		if pair.AccessToken != "access-token" || !pair.AccessTokenExpiresAt.Equal(accessExp) {
			t.Errorf("access = %q, %v; want the issuer's token and expiry", pair.AccessToken, pair.AccessTokenExpiresAt)
		}
		if !refreshTokenPattern.MatchString(pair.RefreshToken) {
			t.Errorf("refresh token %q is not 43 characters of unpadded base64url", pair.RefreshToken)
		}
		if raw, err := base64.RawURLEncoding.DecodeString(pair.RefreshToken); err != nil || len(raw) != 32 {
			t.Errorf("refresh token decodes to %d bytes (err %v), want 32", len(raw), err)
		}
		if want := time.Now().Add(refreshTTL); !pair.RefreshTokenExpiresAt.Equal(want) {
			t.Errorf("refresh expiry = %v, want %v", pair.RefreshTokenExpiresAt, want)
		}

		// FR-013: only the hash is stored.
		if string(stored.Hash) != string(hashOf(pair.RefreshToken)) {
			t.Error("stored hash is not SHA-256 of the returned refresh token")
		}
		if stored.UserID != testUserID || !uuidPattern.MatchString(stored.FamilyID) ||
			!stored.ExpiresAt.Equal(pair.RefreshTokenExpiresAt) {
			t.Errorf("stored token = %+v", stored)
		}
	})
}

// FR-001, FR-002: later sign-ins reuse the existing user.
func TestGuestReusesExistingUser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		gomock.InOrder(
			d.tx.EXPECT().LockSingleUser(gomock.Any()).Return(nil),
			d.tx.EXPECT().FirstUser(gomock.Any()).Return(auth.User{ID: testUserID}, true, nil),
			d.tx.EXPECT().InsertRefreshToken(gomock.Any(), gomock.Any()).Return(nil),
			d.tokens.EXPECT().Issue(testUserID).Return("access-token", time.Now(), nil),
		)
		d.tx.EXPECT().CreateUser(gomock.Any()).Times(0)

		if _, err := d.svc.Guest(context.Background()); err != nil {
			t.Fatalf("Guest: %v", err)
		}
	})
}

// FR-003: each sign-in starts its own session with a new family and a new token.
func TestGuestStartsNewFamilyEachTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		var stored []auth.RefreshToken
		d.tx.EXPECT().LockSingleUser(gomock.Any()).Return(nil).Times(2)
		d.tx.EXPECT().FirstUser(gomock.Any()).Return(auth.User{ID: testUserID}, true, nil).Times(2)
		d.tx.EXPECT().InsertRefreshToken(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, rt auth.RefreshToken) error { stored = append(stored, rt); return nil }).
			Times(2)
		d.tokens.EXPECT().Issue(testUserID).Return("access-token", time.Now(), nil).Times(2)

		first, err := d.svc.Guest(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		second, err := d.svc.Guest(context.Background())
		if err != nil {
			t.Fatal(err)
		}

		if stored[0].FamilyID == stored[1].FamilyID {
			t.Error("two sign-ins share a family ID")
		}
		if first.RefreshToken == second.RefreshToken {
			t.Error("two sign-ins returned the same refresh token")
		}
	})
}

func TestGuestReturnsErrorWhenTransactionFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		dbErr := errors.New("connection refused")
		d.tx.EXPECT().LockSingleUser(gomock.Any()).Return(dbErr)
		// No access token is issued when nothing was stored.
		d.tokens.EXPECT().Issue(gomock.Any()).Times(0)

		pair, err := d.svc.Guest(context.Background())
		if !errors.Is(err, dbErr) {
			t.Fatalf("err = %v, want it to wrap the database error", err)
		}
		if pair != (auth.TokenPair{}) {
			t.Errorf("pair = %+v, want empty", pair)
		}
	})
}

const (
	oldRefresh = "old-refresh-token-value"
	familyID   = "6f9619ff-8b86-4d01-b42d-00cf4fc964ff"
	tokenRowID = "a3bb189e-8bf9-4888-9912-ace4e6543002"
)

// storedToken is the row for oldRefresh, valid for another hour unless changed by edit.
func storedToken(edit func(*auth.RefreshToken)) auth.RefreshToken {
	rt := auth.RefreshToken{
		ID:        tokenRowID,
		UserID:    testUserID,
		FamilyID:  familyID,
		Hash:      hashOf(oldRefresh),
		ExpiresAt: time.Now().Add(time.Hour),
	}
	if edit != nil {
		edit(&rt)
	}
	return rt
}

// FR-030, SC-004: a valid token is rotated within its family, and the new one lasts 30 days.
func TestRefreshRotatesValidToken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		accessExp := time.Now().Add(15 * time.Minute)
		var stored auth.RefreshToken
		gomock.InOrder(
			d.tx.EXPECT().FindRefreshTokenForUpdate(gomock.Any(), hashOf(oldRefresh)).Return(storedToken(nil), true, nil),
			d.tx.EXPECT().MarkRefreshTokenUsed(gomock.Any(), tokenRowID, time.Now()).Return(nil),
			d.tx.EXPECT().InsertRefreshToken(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, rt auth.RefreshToken) error { stored = rt; return nil }),
			d.tokens.EXPECT().Issue(testUserID).Return("new-access", accessExp, nil),
		)

		pair, err := d.svc.Refresh(context.Background(), oldRefresh)
		if err != nil {
			t.Fatalf("Refresh: %v", err)
		}

		if pair.AccessToken != "new-access" || !pair.AccessTokenExpiresAt.Equal(accessExp) {
			t.Errorf("access = %q, %v", pair.AccessToken, pair.AccessTokenExpiresAt)
		}
		if pair.RefreshToken == oldRefresh || !refreshTokenPattern.MatchString(pair.RefreshToken) {
			t.Errorf("new refresh token = %q, want a fresh 43-character token", pair.RefreshToken)
		}
		if want := time.Now().Add(refreshTTL); !pair.RefreshTokenExpiresAt.Equal(want) {
			t.Errorf("refresh expiry = %v, want %v (sliding)", pair.RefreshTokenExpiresAt, want)
		}
		if stored.FamilyID != familyID || stored.UserID != testUserID ||
			string(stored.Hash) != string(hashOf(pair.RefreshToken)) || !stored.ExpiresAt.Equal(pair.RefreshTokenExpiresAt) {
			t.Errorf("stored = %+v; want same family and user, hash of the new token", stored)
		}
	})
}

// FR-031: unknown and expired tokens are refused and nothing changes. The mocks fail the
// test on any write.
func TestRefreshRefusesUnknownOrExpiredToken(t *testing.T) {
	usedAt := func(rt *auth.RefreshToken) { at := time.Now().Add(-time.Minute); rt.UsedAt = &at }

	cases := []struct {
		name   string
		found  bool
		edit   func(*auth.RefreshToken)
		expire bool // sleep past the stored expiry before refreshing
	}{
		{name: "unknown", found: false},
		{name: "expired", found: true, expire: true},
		// Edge case: expired is checked before used, so nothing is revoked.
		{name: "expired and used", found: true, edit: usedAt, expire: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := newService(t)
				rt := storedToken(tc.edit)
				if tc.expire {
					time.Sleep(2 * time.Hour)
				}
				d.tx.EXPECT().FindRefreshTokenForUpdate(gomock.Any(), hashOf(oldRefresh)).Return(rt, tc.found, nil)

				pair, err := d.svc.Refresh(context.Background(), oldRefresh)

				if !errors.Is(err, auth.ErrInvalidRefreshToken) {
					t.Fatalf("err = %v, want ErrInvalidRefreshToken", err)
				}
				if pair != (auth.TokenPair{}) {
					t.Errorf("pair = %+v, want empty", pair)
				}
			})
		})
	}
}

// FR-032, FR-033, SC-003: a used or revoked token revokes its own family, the revocation is
// committed although the request fails, and the warning names the family but not the token.
func TestRefreshReuseRevokesFamilyAndCommits(t *testing.T) {
	cases := map[string]func(*auth.RefreshToken){
		"used":    func(rt *auth.RefreshToken) { at := time.Now().Add(-time.Minute); rt.UsedAt = &at },
		"revoked": func(rt *auth.RefreshToken) { at := time.Now().Add(-time.Minute); rt.RevokedAt = &at },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				core, logs := observer.New(zap.DebugLevel)
				d := newServiceWithLogger(t, zap.New(core))
				gomock.InOrder(
					d.tx.EXPECT().FindRefreshTokenForUpdate(gomock.Any(), hashOf(oldRefresh)).Return(storedToken(edit), true, nil),
					d.tx.EXPECT().RevokeFamily(gomock.Any(), familyID, time.Now()).Return(nil),
				)

				pair, err := d.svc.Refresh(context.Background(), oldRefresh)

				if !errors.Is(err, auth.ErrRefreshTokenReused) {
					t.Fatalf("err = %v, want ErrRefreshTokenReused", err)
				}
				if pair != (auth.TokenPair{}) {
					t.Errorf("pair = %+v, want empty", pair)
				}
				if len(*d.callbackErrs) != 1 || (*d.callbackErrs)[0] != nil {
					t.Fatalf("callback returned %v; want nil so the revocation commits (research R6)", *d.callbackErrs)
				}

				warns := logs.FilterLevelExact(zap.WarnLevel).All()
				if len(warns) != 1 {
					t.Fatalf("warn logs = %d, want 1", len(warns))
				}
				fields := warns[0].ContextMap()
				if fields["family_id"] != familyID {
					t.Errorf("warn fields = %v, want family_id %s", fields, familyID)
				}
				for _, e := range logs.All() {
					for k, v := range e.ContextMap() {
						if s, ok := v.(string); ok && (s == oldRefresh || strings.Contains(s, oldRefresh)) {
							t.Errorf("log %q field %s contains the refresh token", e.Message, k)
						}
					}
				}
			})
		})
	}
}

func TestRefreshReuseReturnsRevokeError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		dbErr := errors.New("connection reset")
		used := func(rt *auth.RefreshToken) { at := time.Now(); rt.UsedAt = &at }
		d.tx.EXPECT().FindRefreshTokenForUpdate(gomock.Any(), gomock.Any()).Return(storedToken(used), true, nil)
		d.tx.EXPECT().RevokeFamily(gomock.Any(), familyID, gomock.Any()).Return(dbErr)

		_, err := d.svc.Refresh(context.Background(), oldRefresh)

		if !errors.Is(err, dbErr) || errors.Is(err, auth.ErrRefreshTokenReused) {
			t.Fatalf("err = %v, want the database error and not ErrRefreshTokenReused", err)
		}
	})
}

// FR-040: logout revokes the session the token belongs to, in one transaction.
func TestLogoutRevokesKnownTokenFamily(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		gomock.InOrder(
			d.tx.EXPECT().FindRefreshTokenForUpdate(gomock.Any(), hashOf(oldRefresh)).Return(storedToken(nil), true, nil),
			d.tx.EXPECT().RevokeFamily(gomock.Any(), familyID, time.Now()).Return(nil),
		)

		if err := d.svc.Logout(context.Background(), oldRefresh); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if len(*d.callbackErrs) != 1 || (*d.callbackErrs)[0] != nil {
			t.Fatalf("callback returned %v; want one committed transaction", *d.callbackErrs)
		}
	})
}

// FR-041: an unknown token is not an error, and nothing is revoked (the mock fails on any
// RevokeFamily call).
func TestLogoutUnknownTokenIsNotAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newService(t)
		d.tx.EXPECT().FindRefreshTokenForUpdate(gomock.Any(), hashOf(oldRefresh)).Return(auth.RefreshToken{}, false, nil)

		if err := d.svc.Logout(context.Background(), oldRefresh); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
	})
}

// FR-041: an expired, used or already revoked token still revokes its family (harmless) and
// gets the same answer.
func TestLogoutStaleTokenStillRevokes(t *testing.T) {
	cases := map[string]struct {
		edit   func(*auth.RefreshToken)
		expire bool
	}{
		"expired": {expire: true},
		"used":    {edit: func(rt *auth.RefreshToken) { at := time.Now().Add(-time.Minute); rt.UsedAt = &at }},
		"revoked": {edit: func(rt *auth.RefreshToken) { at := time.Now().Add(-time.Minute); rt.RevokedAt = &at }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := newService(t)
				rt := storedToken(tc.edit)
				if tc.expire {
					time.Sleep(2 * time.Hour)
				}
				gomock.InOrder(
					d.tx.EXPECT().FindRefreshTokenForUpdate(gomock.Any(), hashOf(oldRefresh)).Return(rt, true, nil),
					d.tx.EXPECT().RevokeFamily(gomock.Any(), familyID, time.Now()).Return(nil),
				)

				if err := d.svc.Logout(context.Background(), oldRefresh); err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
			})
		})
	}
}

// A database failure is returned, so the handler answers 500 rather than a false 204.
func TestLogoutReturnsDatabaseError(t *testing.T) {
	dbErr := errors.New("connection reset")
	cases := map[string]func(d serviceDeps){
		"find": func(d serviceDeps) {
			d.tx.EXPECT().FindRefreshTokenForUpdate(gomock.Any(), gomock.Any()).Return(auth.RefreshToken{}, false, dbErr)
		},
		"revoke": func(d serviceDeps) {
			d.tx.EXPECT().FindRefreshTokenForUpdate(gomock.Any(), gomock.Any()).Return(storedToken(nil), true, nil)
			d.tx.EXPECT().RevokeFamily(gomock.Any(), gomock.Any(), gomock.Any()).Return(dbErr)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := newService(t)
				setup(d)

				if err := d.svc.Logout(context.Background(), oldRefresh); !errors.Is(err, dbErr) {
					t.Fatalf("err = %v, want the database error", err)
				}
			})
		})
	}
}
