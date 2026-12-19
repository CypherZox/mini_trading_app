package instruments_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/instruments"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/instruments/mocks"
	"go.uber.org/mock/gomock"
)

const userID = "user-1"

func symbols(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%02d", prefix, i+1)
	}
	return out
}

func newService(t *testing.T) (instruments.Service, *mocks.MockWatchlistReader, *mocks.MockRankingRepository) {
	t.Helper()
	ctrl := gomock.NewController(t)
	wl := mocks.NewMockWatchlistReader(ctrl)
	repo := mocks.NewMockRankingRepository(ctrl)
	return instruments.NewService(wl, repo), wl, repo
}

func TestHomeList_FullWatchlistSkipsRanking(t *testing.T) {
	svc, wl, repo := newService(t)
	wl.EXPECT().Symbols(gomock.Any(), userID).Return(symbols("W", 24), nil)
	repo.EXPECT().MostActive(gomock.Any()).Times(0)

	got, err := svc.HomeList(context.Background(), userID)
	if err != nil {
		t.Fatalf("HomeList: %v", err)
	}

	if len(got.Items) != 24 {
		t.Fatalf("len = %d, want 24", len(got.Items))
	}
	for _, it := range got.Items {
		if it.Section != instruments.SectionWatchlist || it.MostActive != nil {
			t.Errorf("item = %+v, want an unranked watchlist item", it)
		}
	}
	if got.MostActiveAsOf != nil {
		t.Errorf("MostActiveAsOf = %v, want nil", got.MostActiveAsOf)
	}
	if len(got.Warnings) != 0 {
		t.Errorf("Warnings = %v, want none", got.Warnings)
	}
}

func TestHomeList_MergesWatchlistAndRanking(t *testing.T) {
	svc, wl, repo := newService(t)
	asOf := time.Date(2026, 12, 17, 21, 0, 0, 0, time.UTC)
	ranking := instruments.Ranking{AsOf: asOf}
	for _, s := range symbols("R", 24) {
		ranking.Entries = append(ranking.Entries, instruments.RankEntry{Symbol: s, Volume: 1, TradeCount: 1})
	}
	wl.EXPECT().Symbols(gomock.Any(), userID).Return(symbols("W", 5), nil)
	repo.EXPECT().MostActive(gomock.Any()).Return(ranking, nil).Times(1)

	got, err := svc.HomeList(context.Background(), userID)
	if err != nil {
		t.Fatalf("HomeList: %v", err)
	}

	var gotSymbols []string
	for _, it := range got.Items {
		gotSymbols = append(gotSymbols, it.Symbol)
	}
	want := append(symbols("W", 5), symbols("R", 19)...)
	if fmt.Sprint(gotSymbols) != fmt.Sprint(want) {
		t.Errorf("symbols = %v, want %v", gotSymbols, want)
	}
	if got.MostActiveAsOf == nil || !got.MostActiveAsOf.Equal(asOf) {
		t.Errorf("MostActiveAsOf = %v, want %v", got.MostActiveAsOf, asOf)
	}
	if len(got.Warnings) != 0 {
		t.Errorf("Warnings = %v, want none", got.Warnings)
	}
}

func TestHomeList_RankingFailureGivesWatchlistAndWarning(t *testing.T) {
	svc, wl, repo := newService(t)
	wl.EXPECT().Symbols(gomock.Any(), userID).Return([]string{"TSLA", "AAPL"}, nil)
	repo.EXPECT().MostActive(gomock.Any()).Return(instruments.Ranking{}, errors.New("alpaca down"))

	got, err := svc.HomeList(context.Background(), userID)
	if err != nil {
		t.Fatalf("HomeList: %v, want no error", err)
	}

	want := []instruments.Item{
		{Symbol: "TSLA", Section: instruments.SectionWatchlist},
		{Symbol: "AAPL", Section: instruments.SectionWatchlist},
	}
	if fmt.Sprint(got.Items) != fmt.Sprint(want) {
		t.Errorf("Items = %+v, want %+v", got.Items, want)
	}
	if fmt.Sprint(got.Warnings) != fmt.Sprint([]string{instruments.WarningMostActiveUnavailable}) {
		t.Errorf("Warnings = %v, want [%s]", got.Warnings, instruments.WarningMostActiveUnavailable)
	}
	if got.MostActiveAsOf != nil {
		t.Errorf("MostActiveAsOf = %v, want nil", got.MostActiveAsOf)
	}
}

func TestHomeList_WatchlistFailureIsReturned(t *testing.T) {
	svc, wl, repo := newService(t)
	cause := errors.New("db down")
	wl.EXPECT().Symbols(gomock.Any(), userID).Return(nil, cause)
	repo.EXPECT().MostActive(gomock.Any()).Times(0)

	if _, err := svc.HomeList(context.Background(), userID); !errors.Is(err, cause) {
		t.Fatalf("err = %v, want it to wrap %v", err, cause)
	}
}
