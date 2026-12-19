package httpx

import (
	"encoding/json"
	"net/http"
)

// Route is one endpoint. Feature modules provide these and the router mounts them.
type Route struct {
	Pattern string // net/http pattern, e.g. "GET /v1/instruments/{symbol}"
	Handler http.Handler
}

func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent, so a failed write can't be reported to the client.
	_ = json.NewEncoder(w).Encode(body)
}
