package bars

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/symbol"
	"go.uber.org/zap"
)

// Messages from the contract.
const (
	msgInvalidSymbol     = `Use 1 to 15 letters, digits, "." or "-".`
	msgInvalidQuery      = "Send a period, a resolution with from and to, or a resolution with before."
	msgInvalidPeriod     = "Use one of 1D, 1W, 1M, 3M, 1Y, 5Y."
	msgInvalidResolution = "Use one of 1Min, 5Min, 30Min, 1Hour, 1Day, 1Week."
	msgInvalidWindow     = "Use Unix seconds with from earlier than to, or a positive before cursor. Do not request a future end."
	msgWindowTooLarge    = "That window holds more than 2000 bars. Ask for a shorter window or a larger resolution."
	msgBusy              = "Market data is busy. Try again in a moment."
	msgUnavailable       = "Couldn't load the chart. Try again."
	msgInternal          = "Something went wrong. Try again."
)

// Retry-After defaults when Alpaca gave no wait, and after a failure (research R8).
const (
	busyRetryAfter        = 10 * time.Second
	unavailableRetryAfter = 5 * time.Second
)

type Handler interface {
	Bars(w http.ResponseWriter, r *http.Request)
}

type handler struct {
	svc Service
	log *zap.Logger
}

func NewHandler(svc Service, log *zap.Logger) Handler {
	return &handler{svc: svc, log: log}
}

func (h *handler) Bars(w http.ResponseWriter, r *http.Request) {
	result, err := h.svc.Bars(r.Context(), r.PathValue("symbol"), r.URL.Query())
	if err == nil {
		httpx.WriteJSON(w, http.StatusOK, toBarsResponse(result))
		return
	}

	var busy *BusyError
	switch {
	case errors.Is(err, symbol.ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_symbol", msgInvalidSymbol)
	case errors.Is(err, ErrInvalidQuery):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_query", msgInvalidQuery)
	case errors.Is(err, ErrInvalidPeriod):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_period", msgInvalidPeriod)
	case errors.Is(err, ErrInvalidResolution):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_resolution", msgInvalidResolution)
	case errors.Is(err, ErrInvalidWindow):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_window", msgInvalidWindow)
	case errors.Is(err, ErrWindowTooLarge):
		httpx.WriteError(w, http.StatusBadRequest, "window_too_large", msgWindowTooLarge)
	case errors.As(err, &busy):
		wait := busy.RetryAfter
		if wait <= 0 {
			wait = busyRetryAfter
		}
		setRetryAfter(w, wait)
		httpx.WriteError(w, http.StatusServiceUnavailable, "market_data_busy", msgBusy)
	case errors.Is(err, ErrUnavailable):
		setRetryAfter(w, unavailableRetryAfter)
		httpx.WriteError(w, http.StatusServiceUnavailable, "market_data_unavailable", msgUnavailable)
	default:
		// The path symbol is safe to log; the query string and headers are not logged.
		h.log.Error("bars request failed", zap.String("symbol", r.PathValue("symbol")), zap.Error(err))
		httpx.WriteError(w, http.StatusInternalServerError, "internal", msgInternal)
	}
}

// setRetryAfter writes whole seconds, rounded up. Headers must be set before WriteError sends
// the status line.
func setRetryAfter(w http.ResponseWriter, d time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(d.Seconds()))))
}
