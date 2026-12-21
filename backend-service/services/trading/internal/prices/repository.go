package prices

//go:generate go tool mockgen -source=repository.go -destination=mocks/repository_mock.go -package=mocks

import (
	"context"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
)

// Repository is the service's view of Alpaca: the snapshots call and the stream's wanted set.
type Repository interface {
	// Snapshots returns the latest trade, quote and previous close per symbol. A symbol Alpaca
	// has no stock data for is absent.
	Snapshots(ctx context.Context, symbols []string) (map[string]Snapshot, error)
	// Want and Unwant change the upstream subscriptions; they return at once.
	Want(symbols []string)
	Unwant(symbols []string)
	// WantQuotes and UnwantQuotes do the same for the quotes group.
	WantQuotes(symbols []string)
	UnwantQuotes(symbols []string)
	// WantBars and UnwantBars do the same for the bars group (feature 006).
	WantBars(symbols []string)
	UnwantBars(symbols []string)
}

type repository struct {
	client alpaca.Client
	stream alpaca.Stream
}

func NewRepository(client alpaca.Client, stream alpaca.Stream) Repository {
	return &repository{client: client, stream: stream}
}

func (r *repository) Snapshots(ctx context.Context, symbols []string) (map[string]Snapshot, error) {
	res, err := r.client.Snapshots(ctx, symbols)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Snapshot, len(res))
	for sym, s := range res {
		var snap Snapshot
		if s.LatestTrade != nil {
			snap.Trade = &Trade{Symbol: sym, Price: s.LatestTrade.Price, Time: s.LatestTrade.Timestamp, Source: SourceAPI}
		}
		if s.LatestQuote != nil {
			snap.Quote = &QuoteTick{Symbol: sym, Bid: s.LatestQuote.BidPrice, Ask: s.LatestQuote.AskPrice, Time: s.LatestQuote.Timestamp, Source: SourceAPI}
		}
		if s.PrevDailyBar != nil {
			c := s.PrevDailyBar.C
			snap.PreviousClose = &c
		}
		out[sym] = snap
	}
	return out, nil
}

func (r *repository) Want(symbols []string)         { r.stream.Subscribe(symbols) }
func (r *repository) Unwant(symbols []string)       { r.stream.Unsubscribe(symbols) }
func (r *repository) WantBars(symbols []string)     { r.stream.SubscribeBars(symbols) }
func (r *repository) UnwantBars(symbols []string)   { r.stream.UnsubscribeBars(symbols) }
func (r *repository) WantQuotes(symbols []string)   { r.stream.SubscribeQuotes(symbols) }
func (r *repository) UnwantQuotes(symbols []string) { r.stream.UnsubscribeQuotes(symbols) }
