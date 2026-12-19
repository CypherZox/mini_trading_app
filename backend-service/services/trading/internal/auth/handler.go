package auth

import (
	"errors"
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"go.uber.org/zap"
)

// Messages are deliberately general: they never say which check failed.
const (
	msgInvalidRequest = "The request body is invalid."
	msgInternal       = "Something went wrong. Try again."
	msgSignInAgain    = "Sign in again."
)

type Handler interface {
	CreateGuest(w http.ResponseWriter, r *http.Request)
	Refresh(w http.ResponseWriter, r *http.Request)
	Logout(w http.ResponseWriter, r *http.Request)
}

type handler struct {
	svc Service
	log *zap.Logger
}

func NewHandler(svc Service, log *zap.Logger) Handler {
	return &handler{svc: svc, log: log}
}

func (h *handler) CreateGuest(w http.ResponseWriter, r *http.Request) {
	var req guestRequest
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", msgInvalidRequest)
		return
	}
	pair, err := h.svc.Guest(r.Context())
	if err != nil {
		h.log.Error("guest sign-in failed", zap.Error(err))
		httpx.WriteError(w, http.StatusInternalServerError, "internal", msgInternal)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toTokenPairResponse(pair))
}

func (h *handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshTokenRequest
	if err := decodeJSON(w, r, &req); err != nil || req.RefreshToken == "" {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", msgInvalidRequest)
		return
	}
	pair, err := h.svc.Refresh(r.Context(), req.RefreshToken)
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, toTokenPairResponse(pair))
	case errors.Is(err, ErrInvalidRefreshToken):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_refresh_token", msgSignInAgain)
	case errors.Is(err, ErrRefreshTokenReused):
		httpx.WriteError(w, http.StatusUnauthorized, "refresh_token_reused", msgSignInAgain)
	default:
		h.log.Error("refresh failed", zap.Error(err))
		httpx.WriteError(w, http.StatusInternalServerError, "internal", msgInternal)
	}
}

// Logout always answers 204 for a well-formed request, so the response never says whether the
// token existed (FR-041).
func (h *handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req refreshTokenRequest
	if err := decodeJSON(w, r, &req); err != nil || req.RefreshToken == "" {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", msgInvalidRequest)
		return
	}
	if err := h.svc.Logout(r.Context(), req.RefreshToken); err != nil {
		h.log.Error("logout failed", zap.Error(err))
		httpx.WriteError(w, http.StatusInternalServerError, "internal", msgInternal)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
