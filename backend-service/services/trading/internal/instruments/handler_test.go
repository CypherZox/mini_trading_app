package instruments_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/instruments"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/instruments/mocks"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func signedIn(context.Context) (string, bool) { return userID, true }

// serveList calls Handler.List with a mocked service and returns the recorded response.
func serveList(t *testing.T, userIDFrom func(context.Context) (string, bool), setup func(*mocks.MockService)) *httptest.ResponseRecorder {
	t.Helper()
	svc := mocks.NewMockService(gomock.NewController(t))
	if setup != nil {
		setup(svc)
	}
	h := instruments.NewHandler(svc, userIDFrom, zap.NewNop())

	rec := httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/v1/instruments", nil))
	return rec
}

// assertJSONFile compares the body with a fixture as decoded JSON, so key order and spacing don't matter.
func assertJSONFile(t *testing.T, body []byte, fixture string) {
	t.Helper()
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("body is not JSON: %v\n%s", err, body)
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("%s is not JSON: %v", fixture, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body does not match %s\n got: %s", fixture, body)
	}
}

func TestList_MixedList(t *testing.T) {
	asOf := time.Date(2026, 12, 17, 0, 59, 0, 59996474, time.UTC)
	list := instruments.List{
		Items: []instruments.Item{
			{Symbol: "NVDA", Section: instruments.SectionWatchlist, MostActive: &instruments.MostActive{Rank: 3, Volume: 308741430, TradeCount: 3105952}},
			{Symbol: "TSLA", Section: instruments.SectionWatchlist},
			{Symbol: "OLB", Section: instruments.SectionMostActive, MostActive: &instruments.MostActive{Rank: 1, Volume: 471163510, TradeCount: 450486}},
		},
		MostActiveAsOf: &asOf,
	}

	rec := serveList(t, signedIn, func(svc *mocks.MockService) {
		svc.EXPECT().HomeList(gomock.Any(), userID).Return(list, nil)
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
	assertJSONFile(t, rec.Body.Bytes(), "testdata/list_mixed.json")
}

func TestList_NoRanking(t *testing.T) {
	list := instruments.List{Items: []instruments.Item{
		{Symbol: "TSLA", Section: instruments.SectionWatchlist},
		{Symbol: "AAPL", Section: instruments.SectionWatchlist},
	}}

	rec := serveList(t, signedIn, func(svc *mocks.MockService) {
		svc.EXPECT().HomeList(gomock.Any(), userID).Return(list, nil)
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	assertJSONFile(t, rec.Body.Bytes(), "testdata/list_watchlist_full.json")
}

func TestList_RankingUnavailable(t *testing.T) {
	list := instruments.List{
		Items:    []instruments.Item{{Symbol: "TSLA", Section: instruments.SectionWatchlist}},
		Warnings: []string{instruments.WarningMostActiveUnavailable},
	}

	rec := serveList(t, signedIn, func(svc *mocks.MockService) {
		svc.EXPECT().HomeList(gomock.Any(), userID).Return(list, nil)
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	assertJSONFile(t, rec.Body.Bytes(), "testdata/list_unavailable.json")
}

func TestList_ServiceErrorIs500WithoutDetails(t *testing.T) {
	rec := serveList(t, signedIn, func(svc *mocks.MockService) {
		svc.EXPECT().HomeList(gomock.Any(), userID).
			Return(instruments.List{}, errors.New("alpaca: status 401, code 40110000; trade_count last_updated"))
	})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not the error shape: %v\n%s", err, rec.Body)
	}
	if body.Error.Code != "internal" || body.Error.Message == "" {
		t.Errorf("error = %+v, want code internal and a message", body.Error)
	}
	for _, leak := range []string{"alpaca", "trade_count", "last_updated", "40110000"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("body contains %q: %s", leak, rec.Body)
		}
	}
}

func TestList_MissingUserIs500(t *testing.T) {
	noUser := func(context.Context) (string, bool) { return "", false }

	rec := serveList(t, noUser, nil) // the service must not be called

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

// T022: a failed home list is logged with the user and the error, and nothing from the request.
func TestList_ServiceErrorIsLogged(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)
	svc := mocks.NewMockService(gomock.NewController(t))
	dbErr := errors.New("connection refused")
	svc.EXPECT().HomeList(gomock.Any(), userID).Return(instruments.List{}, dbErr)
	h := instruments.NewHandler(svc, signedIn, zap.New(core))

	req := httptest.NewRequest(http.MethodGet, "/v1/instruments", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	h.List(httptest.NewRecorder(), req)

	entries := logs.FilterLevelExact(zap.ErrorLevel).All()
	if len(entries) != 1 {
		t.Fatalf("error log entries = %d, want 1", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["user_id"] != userID || fields["error"] != dbErr.Error() {
		t.Errorf("fields = %v, want user_id %q and error %q", fields, userID, dbErr)
	}
	for _, e := range logs.All() {
		if strings.Contains(e.Message+fmtFields(e.ContextMap()), "secret-token") {
			t.Errorf("log contains the token: %v", e)
		}
	}
}

func fmtFields(m map[string]any) string {
	b, _ := json.Marshal(m)
	return string(b)
}
