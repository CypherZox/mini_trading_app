package instruments

import (
	"context"
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"go.uber.org/zap"
)

type Handler interface {
	List(w http.ResponseWriter, r *http.Request)
}

type handler struct {
	svc    Service
	userID func(context.Context) (string, bool)
	log    *zap.Logger
}

// NewHandler takes the function that reads the signed-in user from the request context,
// which the auth middleware (feature 003) provides. Passing it in keeps this package
// independent of how auth stores the user.
func NewHandler(svc Service, userID func(context.Context) (string, bool), log *zap.Logger) Handler {
	return &handler{svc: svc, userID: userID, log: log}
}

// List serves GET /v1/instruments.
func (h *handler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(r.Context())
	if !ok {
		// The auth middleware should have rejected the request, so this is a wiring bug.
		h.log.Error("instruments route without a verified user")
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
		return
	}

	list, err := h.svc.HomeList(r.Context(), userID)
	if err != nil {
		// Only the user and the error: never headers, which carry the access token.
		h.log.Error("home list failed", zap.String("user_id", userID), zap.Error(err))
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "Couldn't load the list. Try again.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(list))
}
