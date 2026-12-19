package health

import (
	"net/http"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
)

type Handler interface {
	Live(w http.ResponseWriter, r *http.Request)
}

type handler struct{}

func NewHandler() Handler { return &handler{} }

// Live reports that the process is up. It doesn't check dependencies.
func (h *handler) Live(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
