package watchlist

import (
	"errors"
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
	"go.uber.org/zap"
)

// Messages from research R6.
const (
	msgInternal      = "Something went wrong. Try again."
	msgInvalidSymbol = `Use 1 to 15 letters, digits, "." or "-".`
	msgFull          = "Your watchlist can hold up to 24 symbols. Remove one to add another."
	msgSignInAgain   = "Sign in again."
)

type Handler interface {
	List(w http.ResponseWriter, r *http.Request)
	Add(w http.ResponseWriter, r *http.Request)
	Remove(w http.ResponseWriter, r *http.Request)
}

type handler struct {
	svc Service
	log *zap.Logger
}

func NewHandler(svc Service, log *zap.Logger) Handler {
	return &handler{svc: svc, log: log}
}

func (h *handler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.user(w, r)
	if !ok {
		return
	}
	items, err := h.svc.List(r.Context(), userID)
	if err != nil {
		h.internal(w, "list watchlist failed", userID, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toListResponse(items))
}

// user returns the verified user. It is only missing if the route was wired without
// RequireAuth, which is a bug, so the answer is a 500.
func (h *handler) user(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		h.log.Error("watchlist route without a verified user")
		httpx.WriteError(w, http.StatusInternalServerError, "internal", msgInternal)
	}
	return userID, ok
}

func (h *handler) internal(w http.ResponseWriter, msg, userID string, err error) {
	h.log.Error(msg, zap.String("user_id", userID), zap.Error(err))
	httpx.WriteError(w, http.StatusInternalServerError, "internal", msgInternal)
}

func (h *handler) Add(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.user(w, r)
	if !ok {
		return
	}
	items, err := h.svc.Add(r.Context(), userID, r.PathValue("symbol"))
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, toListResponse(items))
	case errors.Is(err, ErrInvalidSymbol):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_symbol", msgInvalidSymbol)
	case errors.Is(err, ErrWatchlistFull):
		httpx.WriteError(w, http.StatusConflict, "watchlist_full", msgFull)
	case errors.Is(err, ErrUserNotFound):
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", msgSignInAgain)
	default:
		h.internal(w, "add to watchlist failed", userID, err)
	}
}

func (h *handler) Remove(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.user(w, r)
	if !ok {
		return
	}
	items, err := h.svc.Remove(r.Context(), userID, r.PathValue("symbol"))
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, toListResponse(items))
	case errors.Is(err, ErrInvalidSymbol):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_symbol", msgInvalidSymbol)
	default:
		h.internal(w, "remove from watchlist failed", userID, err)
	}
}
