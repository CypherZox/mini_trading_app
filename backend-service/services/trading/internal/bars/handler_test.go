package bars_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/bars"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/bars/mocks"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/symbol"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

const goodToken = "good.token.value"

type stubVerifier struct{}

func (stubVerifier) Verify(token string) (string, error) {
	if token == goodToken {
		return "0b0e6a4e-6d4c-4b8e-9a51-1f2d3c4b5a69", nil
	}
	return "", errors.New("bad token")
}

// newServer serves the real bars routes, middleware included, in front of a mock service.
func newServer(t *testing.T) (*http.ServeMux, *mocks.MockService) {
	t.Helper()
	svc := mocks.NewMockService(gomock.NewController(t))
	mux := http.NewServeMux()
	for _, r := range bars.NewRoutes(bars.NewHandler(svc, zap.NewNop()), stubVerifier{}) {
		mux.Handle(r.Pattern, r.Handler)
	}
	return mux, svc
}

func get(mux http.Handler, path, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func decode(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("body is not a JSON object: %v: %s", err, raw)
	}
	return v
}

func assertNoStore(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func assertError(t *testing.T, w *httptest.ResponseRecorder, status int, code, message string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d: %s", w.Code, status, w.Body)
	}
	e, _ := decode(t, w.Body.Bytes())["error"].(map[string]any)
	if e["code"] != code || e["message"] != message {
		t.Errorf("error = %v, want %s %q", e, code, message)
	}
	assertNoStore(t, w)
}

var periodResult = bars.Result{
	Symbol: "AAPL", Period: bars.Period1D, Resolution: bars.Res5Min,
	Window:  bars.Window{From: time.Unix(1797584400, 0), To: time.Unix(1797642000, 0)},
	HasMore: true,
	Bars: []bars.Bar{
		{Time: time.Unix(1797584400, 0), Open: 331.1, High: 331.4, Low: 330.9, Close: 331.2, Volume: 1520, TradeCount: 41, VWAP: 331.15},
		{Time: time.Unix(1797584700, 0), Open: 331.2, High: 331.3, Low: 331, Close: 331, Volume: 0.5, TradeCount: 2, VWAP: 331.1},
	},
}

// Contract 200: the symbol reaches the service as sent; the body matches the golden file.
func TestHandler_Period(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Bars(gomock.Any(), "aapl", url.Values{"period": {"1D"}}).Return(periodResult, nil)

	w := get(mux, "/v1/instruments/aapl/bars?period=1D", goodToken)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	want, err := os.ReadFile("testdata/bars_period.json")
	if err != nil {
		t.Fatal(err)
	}
	if got, wnt := decode(t, w.Body.Bytes()), decode(t, want); !reflect.DeepEqual(got, wnt) {
		t.Errorf("body = %v\nwant %v", got, wnt)
	}
	assertNoStore(t, w)
}

// FR-024: nothing to show is a 200 with an empty list, never null.
func TestHandler_EmptyResult(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Bars(gomock.Any(), "NOPE", gomock.Any()).Return(bars.Result{
		Symbol: "NOPE", Period: bars.Period1D, Resolution: bars.Res5Min,
		Window: bars.Window{From: time.Unix(1000, 0), To: time.Unix(2000, 0)},
	}, nil)

	w := get(mux, "/v1/instruments/NOPE/bars?period=1D", goodToken)

	body := decode(t, w.Body.Bytes())
	if pts, ok := body["points"].([]any); w.Code != http.StatusOK || !ok || len(pts) != 0 || body["hasMore"] != false {
		t.Errorf("status %d, body %v; want points [] and hasMore false", w.Code, body)
	}
}

// data-model.md Errors; contract 400 messages.
func TestHandler_BadRequests(t *testing.T) {
	cases := []struct {
		err           error
		code, message string
	}{
		{symbol.ErrInvalid, "invalid_symbol", `Use 1 to 15 letters, digits, "." or "-".`},
		{bars.ErrInvalidQuery, "invalid_query", "Send a period, a resolution with from and to, or a resolution with before."},
		{bars.ErrInvalidPeriod, "invalid_period", "Use one of 1D, 1W, 1M, 3M, 1Y, 5Y."},
		{bars.ErrInvalidResolution, "invalid_resolution", "Use one of 1Min, 5Min, 30Min, 1Hour, 1Day, 1Week."},
		{bars.ErrInvalidWindow, "invalid_window", "Use Unix seconds with from earlier than to, or a positive before cursor. Do not request a future end."},
		{bars.ErrWindowTooLarge, "window_too_large", "That window holds more than 2000 bars. Ask for a shorter window or a larger resolution."},
	}
	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			mux, svc := newServer(t)
			svc.EXPECT().Bars(gomock.Any(), gomock.Any(), gomock.Any()).Return(bars.Result{}, c.err)

			assertError(t, get(mux, "/v1/instruments/AAPL/bars?period=1D", goodToken), http.StatusBadRequest, c.code, c.message)
		})
	}
}

func TestHandler_NoToken(t *testing.T) {
	mux, _ := newServer(t)

	w := get(mux, "/v1/instruments/AAPL/bars?period=1D", "")

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	assertNoStore(t, w)
}

// An unexpected error says nothing about itself.
func TestHandler_UnexpectedError(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Bars(gomock.Any(), gomock.Any(), gomock.Any()).Return(bars.Result{}, errors.New("db password is hunter2"))

	w := get(mux, "/v1/instruments/AAPL/bars?period=1D", goodToken)

	assertError(t, w, http.StatusInternalServerError, "internal", "Something went wrong. Try again.")
}

// US2: an explicit window passes through; the body has period null and the window used.
func TestHandler_ExplicitWindow(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Bars(gomock.Any(), "BTCUSD", url.Values{"resolution": {"1Hour"}, "from": {"1300000000"}, "to": {"1302592000"}}).
		Return(bars.Result{
			Symbol: "BTCUSD", Resolution: bars.Res1Hour,
			Window: bars.Window{From: time.Unix(1300000000, 0), To: time.Unix(1302595200, 0)},
		}, nil)

	w := get(mux, "/v1/instruments/BTCUSD/bars?resolution=1Hour&from=1300000000&to=1302592000", goodToken)

	body := decode(t, w.Body.Bytes())
	if v, ok := body["period"]; !ok || v != nil {
		t.Errorf("period = %v (present %v), want null", v, ok)
	}
	if body["from"] != float64(1300000000) || body["to"] != float64(1302595200) || body["resolution"] != "1Hour" {
		t.Errorf("body = %v", body)
	}
}

// Research R8: 503 with a Retry-After the app can honour.
func TestHandler_MarketDataDown(t *testing.T) {
	cases := []struct {
		name, code, message, retryAfter string
		err                             error
	}{
		{"busy", "market_data_busy", "Market data is busy. Try again in a moment.", "12", &bars.BusyError{RetryAfter: 12 * time.Second}},
		{"busy without a wait", "market_data_busy", "Market data is busy. Try again in a moment.", "10", &bars.BusyError{}},
		{"unavailable", "market_data_unavailable", "Couldn't load the chart. Try again.", "5", bars.ErrUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mux, svc := newServer(t)
			svc.EXPECT().Bars(gomock.Any(), gomock.Any(), gomock.Any()).Return(bars.Result{}, c.err)

			w := get(mux, "/v1/instruments/AAPL/bars?period=1D", goodToken)

			assertError(t, w, http.StatusServiceUnavailable, c.code, c.message)
			if got := w.Header().Get("Retry-After"); got != c.retryAfter {
				t.Errorf("Retry-After = %q, want %s", got, c.retryAfter)
			}
		})
	}
}

// Feature 006 FR-040: a 1Min window is answered with resolution 1Min.
func TestHandler_OneMinuteWindow(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Bars(gomock.Any(), "AAPL", url.Values{"resolution": {"1Min"}, "from": {"1797604200"}, "to": {"1797604800"}}).
		Return(bars.Result{
			Symbol: "AAPL", Resolution: bars.Res1Min,
			Window: bars.Window{From: time.Unix(1797604200, 0), To: time.Unix(1797604800, 0)},
			Bars:   []bars.Bar{{Time: time.Unix(1797604200, 0), Open: 1, High: 2, Low: 0.5, Close: 1.5}},
		}, nil)

	w := get(mux, "/v1/instruments/AAPL/bars?resolution=1Min&from=1797604200&to=1797604800", goodToken)
	body := decode(t, w.Body.Bytes())
	if body["resolution"] != "1Min" || body["from"] != float64(1797604200) {
		t.Errorf("body = %v", body)
	}
	if pts, _ := body["points"].([]any); len(pts) != 1 || pts[0].(map[string]any)["time"] != float64(1797604200) {
		t.Errorf("points = %v, want one point at the window's start, in Unix seconds", body["points"])
	}
}
