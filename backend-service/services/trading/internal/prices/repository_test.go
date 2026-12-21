package prices_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	alpacamocks "github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca/mocks"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices"
	"go.uber.org/mock/gomock"
)

func newRepo(t *testing.T) (prices.Repository, *alpacamocks.MockClient, *alpacamocks.MockStream) {
	t.Helper()
	ctrl := gomock.NewController(t)
	client, stream := alpacamocks.NewMockClient(ctrl), alpacamocks.NewMockStream(ctrl)
	return prices.NewRepository(client, stream), client, stream
}

// dtos.md §4, research R7: snapshot parts map to domain ticks with source api; missing parts
// are nil; symbols Alpaca left out stay absent.
func TestRepository_SnapshotsMapping(t *testing.T) {
	repo, client, _ := newRepo(t)
	tradeAt := time.Date(2026, 12, 18, 21, 24, 11, 366390406, time.UTC)
	quoteAt := time.Date(2026, 12, 18, 21, 0, 1, 0, time.UTC)
	symbols := []string{"AAPL", "BRK.B", "BTCUSD"}
	client.EXPECT().Snapshots(gomock.Any(), symbols).Return(alpaca.SnapshotsResponse{
		"AAPL": {
			LatestTrade:  &alpaca.Trade{Price: 337.56, Timestamp: tradeAt},
			LatestQuote:  &alpaca.Quote{BidPrice: 321.54, AskPrice: 0, Timestamp: quoteAt},
			PrevDailyBar: &alpaca.Bar{C: 328.68},
		},
		"BRK.B": {LatestQuote: &alpaca.Quote{BidPrice: 500.8, AskPrice: 501.2, Timestamp: quoteAt}},
	}, nil)

	got, err := repo.Snapshots(context.Background(), symbols)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]prices.Snapshot{
		"AAPL": {
			Trade:         &prices.Trade{Symbol: "AAPL", Price: 337.56, Time: tradeAt, Source: prices.SourceAPI},
			Quote:         &prices.QuoteTick{Symbol: "AAPL", Bid: 321.54, Ask: 0, Time: quoteAt, Source: prices.SourceAPI},
			PreviousClose: ptr(328.68),
		},
		"BRK.B": {
			Quote: &prices.QuoteTick{Symbol: "BRK.B", Bid: 500.8, Ask: 501.2, Time: quoteAt, Source: prices.SourceAPI},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// Research R7: a failed call comes back as Alpaca's error, so the backfill can log its status.
func TestRepository_SnapshotsError(t *testing.T) {
	repo, client, _ := newRepo(t)
	client.EXPECT().Snapshots(gomock.Any(), gomock.Any()).Return(nil, &alpaca.APIError{Status: 429})

	_, err := repo.Snapshots(context.Background(), []string{"AAPL"})
	var apiErr *alpaca.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 429 {
		t.Fatalf("err = %v, want the APIError with status 429", err)
	}
}

// FR-003: wanting and unwanting change the stream's subscriptions.
func TestRepository_WantUnwant(t *testing.T) {
	repo, _, stream := newRepo(t)
	stream.EXPECT().Subscribe([]string{"AAPL"})
	stream.EXPECT().Unsubscribe([]string{"MSFT"})
	repo.Want([]string{"AAPL"})
	repo.Unwant([]string{"MSFT"})
}

// Feature 006, research R5: the bars group goes to the stream's bars methods, symbols as given.
func TestRepository_WantBarsDrivesStreamBarsGroup(t *testing.T) {
	repo, _, stream := newRepo(t)
	gomock.InOrder(
		stream.EXPECT().SubscribeBars([]string{"AAPL", "TSLA"}),
		stream.EXPECT().UnsubscribeBars([]string{"TSLA"}),
	)
	repo.WantBars([]string{"AAPL", "TSLA"})
	repo.UnwantBars([]string{"TSLA"})
}

// Owner decision 2026-12-20: quotes are their own upstream group.
func TestRepository_WantQuotesDrivesStreamQuotesGroup(t *testing.T) {
	repo, _, stream := newRepo(t)
	gomock.InOrder(
		stream.EXPECT().SubscribeQuotes([]string{"AAPL"}),
		stream.EXPECT().UnsubscribeQuotes([]string{"AAPL"}),
	)
	repo.WantQuotes([]string{"AAPL"})
	repo.UnwantQuotes([]string{"AAPL"})
}
