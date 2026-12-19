package watchlist_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/watchlist"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/watchlist/mocks"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

const goodToken = "good.token.value"

// stubVerifier accepts goodToken only, as userID.
type stubVerifier struct{}

func (stubVerifier) Verify(token string) (string, error) {
	if token == goodToken {
		return userID, nil
	}
	return "", errors.New("bad token")
}

// newServer serves the real watchlist routes, middleware included, in front of a mock service.
func newServer(t *testing.T) (*http.ServeMux, *mocks.MockService) {
	t.Helper()
	svc := mocks.NewMockService(gomock.NewController(t))
	mux := http.NewServeMux()
	for _, r := range watchlist.NewRoutes(watchlist.NewHandler(svc, zap.NewNop()), stubVerifier{}) {
		mux.Handle(r.Pattern, r.Handler)
	}
	return mux, svc
}

func do(mux http.Handler, method, path string, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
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

func assertBodyEqualsFile(t *testing.T, w *httptest.ResponseRecorder, file string) {
	t.Helper()
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if g, wnt := decode(t, w.Body.Bytes()), decode(t, want); !reflect.DeepEqual(g, wnt) {
		t.Errorf("body = %v\nwant %v", g, wnt)
	}
}

func assertError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) map[string]any {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d: %s", w.Code, status, w.Body)
	}
	e, _ := decode(t, w.Body.Bytes())["error"].(map[string]any)
	if e["code"] != code {
		t.Errorf("code = %v, want %s", e["code"], code)
	}
	return e
}

// FR-053: never stored by shared caches, errors included.
func assertNoStore(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

// FR-001, FR-040: the list in the contract's shape.
func TestGetWatchlistReturnsList(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().List(gomock.Any(), userID).Return(sampleItems, nil)

	w := do(mux, http.MethodGet, "/v1/watchlist", goodToken)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body)
	}
	assertBodyEqualsFile(t, w, "testdata/list.json")
	assertNoStore(t, w)
}

// FR-002: items is always an array.
func TestGetWatchlistEmptyIsEmptyArray(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().List(gomock.Any(), userID).Return(nil, nil)

	w := do(mux, http.MethodGet, "/v1/watchlist", goodToken)

	if got := strings.TrimSpace(w.Body.String()); got != `{"items":[]}` {
		t.Fatalf("body = %s, want {\"items\":[]}", got)
	}
}

// FR-050: no token, no service call.
func TestGetWatchlistWithoutTokenIs401(t *testing.T) {
	mux, _ := newServer(t) // the mock fails the test if the service is called

	w := do(mux, http.MethodGet, "/v1/watchlist", "")

	assertError(t, w, http.StatusUnauthorized, "unauthorized")
	assertNoStore(t, w)
}

// FR-051: a user in the query is ignored.
func TestGetWatchlistIgnoresUserIDInQuery(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().List(gomock.Any(), userID).Return(sampleItems, nil)

	if w := do(mux, http.MethodGet, "/v1/watchlist?userId=11111111-2222-4333-8444-555555555555", goodToken); w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestGetWatchlistServiceErrorIs500(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().List(gomock.Any(), userID).Return(nil, errors.New("dial tcp 10.0.0.5:5432: connection refused"))

	w := do(mux, http.MethodGet, "/v1/watchlist", goodToken)

	assertError(t, w, http.StatusInternalServerError, "internal")
	if strings.Contains(w.Body.String(), "5432") {
		t.Errorf("body leaks the error: %s", w.Body)
	}
	assertNoStore(t, w)
}

// FR-010, FR-040: the symbol comes from the path as sent; the service's list is returned.
func TestPutAddsAndReturnsList(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Add(gomock.Any(), userID, "brk.b").Return(sampleItems, nil)

	w := do(mux, http.MethodPut, "/v1/watchlist/brk.b", goodToken)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body)
	}
	assertBodyEqualsFile(t, w, "testdata/list.json")
	assertNoStore(t, w)
}

// FR-030, FR-041
func TestPutInvalidSymbolIs400(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Add(gomock.Any(), userID, "AA PL").Return(nil, watchlist.ErrInvalidSymbol)

	w := do(mux, http.MethodPut, "/v1/watchlist/AA%20PL", goodToken)

	e := assertError(t, w, http.StatusBadRequest, "invalid_symbol")
	if e["message"] != `Use 1 to 15 letters, digits, "." or "-".` {
		t.Errorf("message = %v", e["message"])
	}
	assertNoStore(t, w)
}

// FR-012, FR-041: the message states the limit and what to do.
func TestPutWhenFullIs409(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Add(gomock.Any(), userID, "TSLA").Return(nil, watchlist.ErrWatchlistFull)

	w := do(mux, http.MethodPut, "/v1/watchlist/TSLA", goodToken)

	e := assertError(t, w, http.StatusConflict, "watchlist_full")
	if e["message"] != "Your watchlist can hold up to 24 symbols. Remove one to add another." {
		t.Errorf("message = %v", e["message"])
	}
	assertNoStore(t, w)
}

// Research R8: the token's user is gone, so the app should sign in again.
func TestPutForMissingUserIs401(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Add(gomock.Any(), userID, "TSLA").Return(nil, watchlist.ErrUserNotFound)

	assertError(t, do(mux, http.MethodPut, "/v1/watchlist/TSLA", goodToken), http.StatusUnauthorized, "unauthorized")
}

// FR-020, FR-040
func TestDeleteRemovesAndReturnsList(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Remove(gomock.Any(), userID, "msft").Return(sampleItems, nil)

	w := do(mux, http.MethodDelete, "/v1/watchlist/msft", goodToken)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body)
	}
	assertBodyEqualsFile(t, w, "testdata/list.json")
	assertNoStore(t, w)
}

// FR-030
func TestDeleteInvalidSymbolIs400(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Remove(gomock.Any(), userID, "$AAPL").Return(nil, watchlist.ErrInvalidSymbol)

	assertError(t, do(mux, http.MethodDelete, "/v1/watchlist/$AAPL", goodToken), http.StatusBadRequest, "invalid_symbol")
}

func TestDeleteServiceErrorIs500(t *testing.T) {
	mux, svc := newServer(t)
	svc.EXPECT().Remove(gomock.Any(), userID, "MSFT").Return(nil, errors.New("connection refused"))

	assertError(t, do(mux, http.MethodDelete, "/v1/watchlist/MSFT", goodToken), http.StatusInternalServerError, "internal")
}
