package watchlist_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/watchlist"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/watchlist/mocks"
	"go.uber.org/mock/gomock"
)

const userID = "0b0e6a4e-6d4c-4b8e-9a51-1f2d3c4b5a69"

var sampleItems = []watchlist.Item{
	{Symbol: "NVDA", AddedAt: time.UnixMilli(1797469140059)},
	{Symbol: "BRK.B", AddedAt: time.UnixMilli(1797382740059)},
}

func newService(t *testing.T) (watchlist.Service, *mocks.MockRepository) {
	t.Helper()
	repo := mocks.NewMockRepository(gomock.NewController(t))
	return watchlist.NewService(repo), repo
}

// FR-030, FR-031: format only, stored upper-case.
func TestNormalizeSymbol(t *testing.T) {
	valid := map[string]string{
		"AAPL":                  "AAPL",
		"brk.b":                 "BRK.B",
		"BTC-USD":               "BTC-USD",
		"a":                     "A",
		strings.Repeat("x", 15): strings.Repeat("X", 15),
	}
	for in, want := range valid {
		got, err := watchlist.NormalizeSymbol(in)
		if err != nil || got != want {
			t.Errorf("NormalizeSymbol(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	invalid := []string{"", strings.Repeat("X", 16), "AA PL", "$AAPL", "/", "a/b", ".", "..", "ÄPPLE", "ß", "AA\tPL"}
	for _, in := range invalid {
		got, err := watchlist.NormalizeSymbol(in)
		if !errors.Is(err, watchlist.ErrInvalidSymbol) || got != "" {
			t.Errorf("NormalizeSymbol(%q) = %q, %v; want ErrInvalidSymbol", in, got, err)
		}
	}
}

// FR-001
func TestListReturnsRepositoryItems(t *testing.T) {
	svc, repo := newService(t)
	repo.EXPECT().List(gomock.Any(), userID).Return(sampleItems, nil)

	items, err := svc.List(context.Background(), userID)

	if err != nil || !slices.Equal(items, sampleItems) {
		t.Fatalf("List = %v, %v; want %v", items, err, sampleItems)
	}
}

func TestListPassesRepositoryErrorThrough(t *testing.T) {
	svc, repo := newService(t)
	dbErr := errors.New("connection refused")
	repo.EXPECT().List(gomock.Any(), userID).Return(nil, dbErr)

	if _, err := svc.List(context.Background(), userID); !errors.Is(err, dbErr) {
		t.Fatalf("err = %v, want the repository error", err)
	}
}

// FR-030: a bad symbol is refused before anything is written. The mock fails on any call.
func TestAddInvalidSymbolNeverReachesRepository(t *testing.T) {
	svc, _ := newService(t)

	if _, err := svc.Add(context.Background(), userID, "AA PL"); !errors.Is(err, watchlist.ErrInvalidSymbol) {
		t.Fatalf("err = %v, want ErrInvalidSymbol", err)
	}
}

// FR-031, FR-040: the symbol is stored upper-case, and the result is the list after the add.
func TestAddNormalisesAndReturnsList(t *testing.T) {
	svc, repo := newService(t)
	gomock.InOrder(
		repo.EXPECT().Add(gomock.Any(), userID, "AAPL", watchlist.MaxItems).Return(nil),
		repo.EXPECT().List(gomock.Any(), userID).Return(sampleItems, nil),
	)

	items, err := svc.Add(context.Background(), userID, "aapl")

	if err != nil || !slices.Equal(items, sampleItems) {
		t.Fatalf("Add = %v, %v; want %v", items, err, sampleItems)
	}
}

// FR-012, research R8: refusals from the repository pass through, and no list is read.
func TestAddPassesRefusalsThrough(t *testing.T) {
	for _, want := range []error{watchlist.ErrWatchlistFull, watchlist.ErrUserNotFound} {
		svc, repo := newService(t)
		repo.EXPECT().Add(gomock.Any(), userID, "TSLA", watchlist.MaxItems).Return(want)

		if _, err := svc.Add(context.Background(), userID, "TSLA"); !errors.Is(err, want) {
			t.Errorf("err = %v, want %v", err, want)
		}
	}
}

// FR-030
func TestRemoveInvalidSymbolNeverReachesRepository(t *testing.T) {
	svc, _ := newService(t)

	if _, err := svc.Remove(context.Background(), userID, "a/b"); !errors.Is(err, watchlist.ErrInvalidSymbol) {
		t.Fatalf("err = %v, want ErrInvalidSymbol", err)
	}
}

// FR-031, FR-040
func TestRemoveNormalisesAndReturnsList(t *testing.T) {
	svc, repo := newService(t)
	gomock.InOrder(
		repo.EXPECT().Remove(gomock.Any(), userID, "MSFT").Return(nil),
		repo.EXPECT().List(gomock.Any(), userID).Return(sampleItems, nil),
	)

	items, err := svc.Remove(context.Background(), userID, "msft")

	if err != nil || !slices.Equal(items, sampleItems) {
		t.Fatalf("Remove = %v, %v; want %v", items, err, sampleItems)
	}
}

func TestRemovePassesRepositoryErrorThrough(t *testing.T) {
	svc, repo := newService(t)
	dbErr := errors.New("connection refused")
	repo.EXPECT().Remove(gomock.Any(), userID, "MSFT").Return(dbErr)

	if _, err := svc.Remove(context.Background(), userID, "MSFT"); !errors.Is(err, dbErr) {
		t.Fatalf("err = %v, want the repository error", err)
	}
}

// FR-060, SC-006: the home list gets symbols only, newest first.
func TestSymbolsReturnsSymbolsInOrder(t *testing.T) {
	svc, repo := newService(t)
	repo.EXPECT().List(gomock.Any(), userID).Return(sampleItems, nil)

	got, err := svc.Symbols(context.Background(), userID)

	if err != nil || !slices.Equal(got, []string{"NVDA", "BRK.B"}) {
		t.Fatalf("Symbols = %v, %v; want [NVDA BRK.B]", got, err)
	}
}

// FR-060: at most MaxItems, whatever the store returns.
func TestSymbolsCapsAtMaxItems(t *testing.T) {
	svc, repo := newService(t)
	many := make([]watchlist.Item, watchlist.MaxItems+3)
	for i := range many {
		many[i] = watchlist.Item{Symbol: strings.Repeat("A", 1+i%15)}
	}
	repo.EXPECT().List(gomock.Any(), userID).Return(many, nil)

	got, err := svc.Symbols(context.Background(), userID)

	if err != nil || len(got) != watchlist.MaxItems {
		t.Fatalf("len = %d, err = %v; want %d", len(got), err, watchlist.MaxItems)
	}
}

func TestSymbolsPassesRepositoryErrorThrough(t *testing.T) {
	svc, repo := newService(t)
	dbErr := errors.New("connection refused")
	repo.EXPECT().List(gomock.Any(), userID).Return(nil, dbErr)

	if _, err := svc.Symbols(context.Background(), userID); !errors.Is(err, dbErr) {
		t.Fatalf("err = %v, want the repository error", err)
	}
}
