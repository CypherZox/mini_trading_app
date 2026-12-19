package prices_test

import (
	"context"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices/mocks"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

var t0 = time.Date(2026, 12, 18, 15, 30, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

func ptr(v float64) *float64 { return &v }

type serviceFixture struct {
	svc       prices.Service
	repo      *mocks.MockRepository
	hub       *mocks.MockHub
	published []prices.Quote
}

// newRelaxed builds a service whose repository and hub accept any call, recording only what
// is published. For tests about prices, not subscriptions.
func newRelaxed(t *testing.T, symbols ...string) *serviceFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	f := &serviceFixture{repo: mocks.NewMockRepository(ctrl), hub: mocks.NewMockHub(ctrl)}
	f.repo.EXPECT().Want(gomock.Any()).AnyTimes()
	f.repo.EXPECT().Unwant(gomock.Any()).AnyTimes()
	f.hub.EXPECT().Track(gomock.Any(), gomock.Any()).AnyTimes()
	f.hub.EXPECT().Untrack(gomock.Any(), gomock.Any()).AnyTimes()
	f.hub.EXPECT().Snapshot(gomock.Any(), gomock.Any()).AnyTimes()
	f.hub.EXPECT().Publish(gomock.Any()).AnyTimes().Do(func(q prices.Quote) { f.published = append(f.published, q) })
	f.svc = prices.NewService(f.repo, f.hub, zap.NewNop())
	if len(symbols) > 0 {
		f.svc.Subscribe(1, symbols)
	}
	return f
}

func apply(svc prices.Service, ticks ...any) {
	for _, tick := range ticks {
		switch v := tick.(type) {
		case prices.Trade:
			svc.Apply(v)
		case prices.QuoteTick:
			svc.ApplyQuote(v)
		}
	}
}

func trade(p float64, d time.Duration) prices.Trade {
	return prices.Trade{Symbol: "AAPL", Price: p, Time: at(d), Source: prices.SourceWS}
}

func quote(bid, ask float64, d time.Duration) prices.QuoteTick {
	return prices.QuoteTick{Symbol: "AAPL", Bid: bid, Ask: ask, Time: at(d), Source: prices.SourceWS}
}

func wantQuote(price float64, basis prices.Basis, bid, ask *float64, asOf time.Duration) prices.Quote {
	return prices.Quote{Symbol: "AAPL", Price: price, Basis: basis, Bid: bid, Ask: ask, AsOf: at(asOf), Source: prices.SourceWS}
}

// FR-011, FR-013, research R6: what each sequence of updates publishes, in order.
func TestApply_PriceRules(t *testing.T) {
	cases := []struct {
		name  string
		ticks []any
		want  []prices.Quote
	}{
		{"first quote → midpoint",
			[]any{quote(100, 102, 0)},
			[]prices.Quote{wantQuote(101, prices.BasisQuote, ptr(100), ptr(102), 0)}},
		{"bid 0 → the ask, bid null",
			[]any{quote(0, 102, 0)},
			[]prices.Quote{wantQuote(102, prices.BasisQuote, nil, ptr(102), 0)}},
		{"ask 0 → the bid, ask null",
			[]any{quote(100, 0, 0)},
			[]prices.Quote{wantQuote(100, prices.BasisQuote, ptr(100), nil, 0)}},
		{"both sides 0 → no price, nothing published",
			[]any{quote(0, 0, 0)},
			nil},
		{"trade at the same time replaces a quote price",
			[]any{quote(100, 102, 0), trade(101.5, 0)},
			[]prices.Quote{
				wantQuote(101, prices.BasisQuote, ptr(100), ptr(102), 0),
				wantQuote(101.5, prices.BasisTrade, ptr(100), ptr(102), 0),
			}},
		{"trade older than the price is dropped, whatever the basis",
			[]any{quote(100, 102, time.Second), trade(99, 0)},
			[]prices.Quote{wantQuote(101, prices.BasisQuote, ptr(100), ptr(102), time.Second)}},
		{"older trade after a trade is dropped",
			[]any{trade(101, time.Second), trade(99, 0)},
			[]prices.Quote{wantQuote(101, prices.BasisTrade, nil, nil, time.Second)}},
		{"newer quote after a trade updates bid and ask only",
			[]any{trade(101, 0), quote(105, 107, time.Second)},
			[]prices.Quote{
				wantQuote(101, prices.BasisTrade, nil, nil, 0),
				wantQuote(101, prices.BasisTrade, ptr(105), ptr(107), 0),
			}},
		{"quote at the trade's time never replaces it",
			[]any{trade(101, 0), quote(105, 107, 0)},
			[]prices.Quote{
				wantQuote(101, prices.BasisTrade, nil, nil, 0),
				wantQuote(101, prices.BasisTrade, ptr(105), ptr(107), 0),
			}},
		{"quote older than the last quote is dropped",
			[]any{trade(101, 0), quote(105, 107, 2*time.Second), quote(90, 91, time.Second)},
			[]prices.Quote{
				wantQuote(101, prices.BasisTrade, nil, nil, 0),
				wantQuote(101, prices.BasisTrade, ptr(105), ptr(107), 0),
			}},
		{"newer quote moves a quote price",
			[]any{quote(100, 102, 0), quote(110, 112, time.Second)},
			[]prices.Quote{
				wantQuote(101, prices.BasisQuote, ptr(100), ptr(102), 0),
				wantQuote(111, prices.BasisQuote, ptr(110), ptr(112), time.Second),
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newRelaxed(t, "AAPL")
			apply(f.svc, tc.ticks...)
			if !reflect.DeepEqual(f.published, tc.want) {
				t.Errorf("published\n got %+v\nwant %+v", f.published, tc.want)
			}
		})
	}
}

// FR-012: the published source is the tick's.
func TestApply_SourceFollowsTick(t *testing.T) {
	f := newRelaxed(t, "AAPL")
	tr := trade(101, 0)
	tr.Source = prices.SourceAPI
	f.svc.Apply(tr)
	if len(f.published) != 1 || f.published[0].Source != prices.SourceAPI {
		t.Fatalf("published %+v, want one quote with source api", f.published)
	}
}

// FR-010: updates for symbols nobody subscribed to are ignored.
func TestApply_IgnoresUnsubscribedSymbols(t *testing.T) {
	f := newRelaxed(t, "MSFT")
	apply(f.svc, trade(101, 0), quote(100, 102, 0))
	if len(f.published) != 0 {
		t.Fatalf("published %+v for an unsubscribed symbol, want nothing", f.published)
	}
}

// newStrict builds a service whose repository and hub accept only the calls a test expects.
func newStrict(t *testing.T) *serviceFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	f := &serviceFixture{repo: mocks.NewMockRepository(ctrl), hub: mocks.NewMockHub(ctrl)}
	f.svc = prices.NewService(f.repo, f.hub, zap.NewNop())
	return f
}

// expectSubscribe sets what a subscription that adds symbols does.
func (f *serviceFixture) expectSubscribe(client uint64, added []string, snapshot []prices.Quote) {
	if len(added) > 0 {
		f.hub.EXPECT().Track(client, added)
	}
	f.hub.EXPECT().Snapshot(client, snapshot)
}

var noQuotes = []prices.Quote{}

func symbolsN(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = prefix + string(rune('A'+i))
	}
	return out
}

// FR-003: a symbol is wanted upstream on its first subscriber and unwanted after its last.
func TestSubscribe_RefcountAcrossClients(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().Want([]string{"AAPL"})
	f.expectSubscribe(1, []string{"AAPL"}, noQuotes)
	if refused := f.svc.Subscribe(1, []string{"AAPL"}); len(refused) != 0 {
		t.Fatalf("refused %v", refused)
	}

	f.expectSubscribe(2, []string{"AAPL"}, noQuotes)
	f.svc.Subscribe(2, []string{"AAPL"}) // no second Want

	f.hub.EXPECT().Untrack(uint64(1), []string{"AAPL"})
	f.svc.Unsubscribe(1, []string{"AAPL"}) // no Unwant: client 2 still holds it

	f.hub.EXPECT().Untrack(uint64(2), []string{"AAPL"})
	f.repo.EXPECT().Unwant([]string{"AAPL"})
	f.svc.Unsubscribe(2, []string{"AAPL"})

	f.svc.Apply(trade(101, 0)) // state is gone: no Publish expected
}

// FR-022: the snapshot holds the requested symbols that have a price, including ones the
// client already held; only new symbols are tracked.
func TestSubscribe_SnapshotHasPricedSymbols(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().Want([]string{"AAPL"})
	f.expectSubscribe(1, []string{"AAPL"}, noQuotes)
	f.svc.Subscribe(1, []string{"AAPL"})
	f.hub.EXPECT().Publish(gomock.Any())
	f.svc.Apply(trade(101, 0))

	priced := []prices.Quote{wantQuote(101, prices.BasisTrade, nil, nil, 0)}
	f.repo.EXPECT().Want([]string{"MSFT"})
	f.expectSubscribe(2, []string{"AAPL", "MSFT"}, priced)
	f.svc.Subscribe(2, []string{"AAPL", "MSFT"})

	f.expectSubscribe(1, nil, priced) // already held: snapshot only
	f.svc.Subscribe(1, []string{"AAPL"})
}

// FR-004 (15, plan Spec alignment), research R2: past 15 distinct symbols, new ones are refused
// for any client; symbols already streaming are still accepted.
func TestSubscribe_CapsDistinctSymbols(t *testing.T) {
	f := newStrict(t)
	fifteen := symbolsN("S", 15)
	f.repo.EXPECT().Want(fifteen)
	f.expectSubscribe(1, fifteen, noQuotes)
	if refused := f.svc.Subscribe(1, fifteen); len(refused) != 0 {
		t.Fatalf("refused %v of the first 15", refused)
	}

	f.expectSubscribe(2, []string{"SA"}, noQuotes)
	refused := f.svc.Subscribe(2, []string{"SA", "XX"})
	if !slices.Equal(refused, []string{"XX"}) {
		t.Fatalf("refused %v, want [XX]", refused)
	}
}

// FR-025: a disconnect drops every symbol the client held.
func TestDrop_UnsubscribesEverything(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().Want([]string{"AAPL", "MSFT"})
	f.expectSubscribe(1, []string{"AAPL", "MSFT"}, noQuotes)
	f.svc.Subscribe(1, []string{"AAPL", "MSFT"})
	f.expectSubscribe(2, []string{"AAPL"}, noQuotes)
	f.svc.Subscribe(2, []string{"AAPL"})

	f.hub.EXPECT().Untrack(uint64(1), []string{"AAPL", "MSFT"})
	f.repo.EXPECT().Unwant([]string{"MSFT"})
	f.svc.Drop(1)

	f.hub.EXPECT().Publish(gomock.Any()) // AAPL still streams for client 2
	f.svc.Apply(trade(101, 0))
}

// FR-008, research R2: a limit rejection rolls the symbols back and tells their clients.
func TestReject_LimitRollsBack(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().Want([]string{"AAPL", "MSFT"})
	f.expectSubscribe(1, []string{"AAPL", "MSFT"}, noQuotes)
	f.svc.Subscribe(1, []string{"AAPL", "MSFT"})
	f.expectSubscribe(2, []string{"MSFT"}, noQuotes)
	f.svc.Subscribe(2, []string{"MSFT"})

	for _, c := range []uint64{1, 2} {
		f.hub.EXPECT().Untrack(c, []string{"MSFT"})
		f.hub.EXPECT().SendError(c, "symbol_limit", []string{"MSFT"})
	}
	f.repo.EXPECT().Unwant([]string{"MSFT"})
	f.svc.Reject(prices.Rejection{Symbols: []string{"MSFT"}, Reason: prices.RejectLimit})

	// MSFT is gone; subscribing again starts over.
	f.repo.EXPECT().Want([]string{"MSFT"})
	f.expectSubscribe(1, []string{"MSFT"}, noQuotes)
	f.svc.Subscribe(1, []string{"MSFT"})
}

// FR-018, research R3: an invalid rejection makes symbols unavailable, reported once.
func TestReject_InvalidMarksUnavailableOnce(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().Want([]string{"YYYY", "ZZZZ"})
	f.expectSubscribe(1, []string{"YYYY", "ZZZZ"}, noQuotes)
	f.svc.Subscribe(1, []string{"YYYY", "ZZZZ"})

	f.hub.EXPECT().Unavailable([]string{"YYYY", "ZZZZ"})
	r := prices.Rejection{Symbols: []string{"YYYY", "ZZZZ"}, Reason: prices.RejectInvalid}
	f.svc.Reject(r)
	f.svc.Reject(r) // already unavailable: no second message
}

// Story 3: clients hear about upstream state changes, and only changes.
func TestSetStatus_OnlyOnChange(t *testing.T) {
	f := newStrict(t)
	f.svc.SetStatus(prices.StatusLive) // the initial state: nothing to say

	f.hub.EXPECT().Status(prices.StatusReconnecting)
	f.svc.SetStatus(prices.StatusReconnecting)
	f.svc.SetStatus(prices.StatusReconnecting)

	f.hub.EXPECT().Status(prices.StatusLive)
	f.svc.SetStatus(prices.StatusLive)
}

func snapAt(price float64, prevClose *float64) prices.Snapshot {
	return prices.Snapshot{
		Trade:         &prices.Trade{Symbol: "AAPL", Price: price, Time: t0, Source: prices.SourceAPI},
		PreviousClose: prevClose,
	}
}

func (f *serviceFixture) expectSnapshots(symbols []string, res map[string]prices.Snapshot, err error) {
	f.repo.EXPECT().Snapshots(gomock.Any(), symbols).Return(res, err)
}

var (
	ctx      = context.Background()
	errAPI   = &alpaca.APIError{Status: 500}
	noneSnap = map[string]prices.Snapshot{}
)

// SC-003, research R7: once every symbol has a price and a previous close, no more calls.
func TestBackfill_NoCallWhenComplete(t *testing.T) {
	f := newRelaxed(t, "AAPL")
	f.expectSnapshots([]string{"AAPL"}, map[string]prices.Snapshot{"AAPL": snapAt(101, ptr(100))}, nil)
	f.svc.Backfill(ctx)
	f.svc.Backfill(ctx) // nothing missing: no second call (the mock allows one)

	if len(f.published) != 1 || f.published[0].Source != prices.SourceAPI || *f.published[0].PreviousClose != 100 {
		t.Fatalf("published %+v, want one api quote with previousClose 100", f.published)
	}
}

// FR-014: every symbol missing a price goes in one call.
func TestBackfill_OneBatchedCall(t *testing.T) {
	five := []string{"AAPL", "AMZN", "MSFT", "NVDA", "TSLA"}
	f := newRelaxed(t, five...)
	f.expectSnapshots(five, noneSnap, nil)
	f.svc.Backfill(ctx)
}

// FR-017: a symbol priced by the stream is still asked for once, for its previous close,
// which every later quote then carries.
func TestBackfill_PreviousCloseOnce(t *testing.T) {
	f := newRelaxed(t, "AAPL")
	f.svc.Apply(trade(101, time.Second))
	f.expectSnapshots([]string{"AAPL"}, map[string]prices.Snapshot{"AAPL": snapAt(99, ptr(100))}, nil)
	f.svc.Backfill(ctx)
	f.svc.Backfill(ctx)

	f.svc.Apply(trade(102, 2*time.Second))
	last := f.published[len(f.published)-1]
	if last.Price != 102 || last.PreviousClose == nil || *last.PreviousClose != 100 {
		t.Fatalf("last published %+v, want price 102 with previousClose 100", last)
	}
	for _, q := range f.published {
		if q.Price == 99 {
			t.Errorf("the snapshot's older trade replaced the stream price: %+v", q)
		}
	}
}

// FR-015, research R6: a snapshot's trade is the price even when its quote is newer.
func TestBackfill_TradeWinsOverQuote(t *testing.T) {
	f := newRelaxed(t, "AAPL")
	snap := snapAt(101, nil)
	snap.Quote = &prices.QuoteTick{Symbol: "AAPL", Bid: 120, Ask: 122, Time: at(time.Second), Source: prices.SourceAPI}
	f.expectSnapshots([]string{"AAPL"}, map[string]prices.Snapshot{"AAPL": snap}, nil)
	f.svc.Backfill(ctx)

	last := f.published[len(f.published)-1]
	if last.Price != 101 || last.Basis != prices.BasisTrade || *last.Bid != 120 || *last.Ask != 122 {
		t.Fatalf("last published %+v, want trade price 101 with bid 120, ask 122", last)
	}
}

// FR-018, SC-005: five completed runs without a price → one unavailable message for every
// symbol marked in that run, and no more polling.
func TestBackfill_UnavailableAfterFiveRuns(t *testing.T) {
	f := newRelaxed(t, "AAPL", "ZZZZ")
	for range 5 {
		f.expectSnapshots([]string{"AAPL", "ZZZZ"}, noneSnap, nil)
	}
	f.hub.EXPECT().Unavailable([]string{"AAPL", "ZZZZ"})
	for range 6 {
		f.svc.Backfill(ctx) // the 6th makes no call
	}
	if got := f.svc.TakeStats().Unavailable; got != 2 {
		t.Errorf("stats unavailable = %d, want 2", got)
	}
}

// Research R7: a failed call isn't an attempt.
func TestBackfill_FailedCallDoesNotCount(t *testing.T) {
	f := newRelaxed(t, "ZZZZ")
	for range 4 {
		f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	}
	for range 3 {
		f.expectSnapshots([]string{"ZZZZ"}, nil, errAPI)
	}
	for range 7 {
		f.svc.Backfill(ctx) // 4 runs counted, 3 failed: not unavailable yet
	}

	f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	f.hub.EXPECT().Unavailable([]string{"ZZZZ"})
	f.svc.Backfill(ctx)
}

// FR-018: a new subscription, from any client, starts polling again from zero.
func TestBackfill_ResubscribeResets(t *testing.T) {
	f := newRelaxed(t, "ZZZZ")
	for range 5 {
		f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	}
	f.hub.EXPECT().Unavailable([]string{"ZZZZ"})
	for range 5 {
		f.svc.Backfill(ctx)
	}

	f.svc.Subscribe(2, []string{"ZZZZ"})
	for range 4 {
		f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
		f.svc.Backfill(ctx) // polled again; 4 runs: not unavailable yet
	}
	f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	f.hub.EXPECT().Unavailable([]string{"ZZZZ"})
	f.svc.Backfill(ctx)
}

// FR-018: a stream price for an unavailable symbol makes it available again.
func TestBackfill_StreamPriceClearsUnavailable(t *testing.T) {
	f := newRelaxed(t, "AAPL")
	for range 5 {
		f.expectSnapshots([]string{"AAPL"}, noneSnap, nil)
	}
	f.hub.EXPECT().Unavailable([]string{"AAPL"})
	for range 5 {
		f.svc.Backfill(ctx)
	}

	f.svc.Apply(trade(101, 0))
	if len(f.published) != 1 {
		t.Fatalf("published %+v, want the stream price", f.published)
	}
	if got := f.svc.TakeStats().Unavailable; got != 0 {
		t.Errorf("stats unavailable = %d, want 0", got)
	}
}

// Constitution VI, research R13: ticks are counted, never logged; counters reset when read.
func TestService_CountsTicksWithoutLogging(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo, hub := mocks.NewMockRepository(ctrl), mocks.NewMockHub(ctrl)
	repo.EXPECT().Want(gomock.Any()).AnyTimes()
	hub.EXPECT().Track(gomock.Any(), gomock.Any()).AnyTimes()
	hub.EXPECT().Snapshot(gomock.Any(), gomock.Any()).AnyTimes()
	hub.EXPECT().Publish(gomock.Any()).AnyTimes()
	core, logs := observer.New(zapcore.DebugLevel)
	svc := prices.NewService(repo, hub, zap.New(core))
	svc.Subscribe(1, []string{"AAPL"})

	for i := range 1000 {
		svc.Apply(trade(100, time.Duration(i)))
		svc.ApplyQuote(quote(99, 101, time.Duration(i)))
	}
	svc.Apply(trade(100, -time.Hour)) // stale

	got := svc.TakeStats()
	if got.Trades != 1001 || got.Quotes != 1000 || got.Dropped != 1 || got.UpstreamSymbols != 1 {
		t.Errorf("stats = %+v, want 1001 trades, 1000 quotes, 1 dropped, 1 upstream symbol", got)
	}
	if again := svc.TakeStats(); again.Trades != 0 || again.Quotes != 0 || again.Dropped != 0 {
		t.Errorf("after reading, stats = %+v, want counters reset", again)
	}
	if n := logs.Len(); n != 0 {
		t.Errorf("%d log lines for ticks, want 0: %v", n, logs.All())
	}
}

// --- Feature 006: capacity in subscriptions (research R2, data-model.md Capacity). ---

// capacityFixture accepts every repository and hub call and records the upstream wants.
type capacityFixture struct {
	svc                prices.Service
	wants, wantsBars   [][]string
	tracks, tracksBars map[uint64][][]string
}

func newCapacity(t *testing.T) *capacityFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo, hub := mocks.NewMockRepository(ctrl), mocks.NewMockHub(ctrl)
	f := &capacityFixture{tracks: map[uint64][][]string{}, tracksBars: map[uint64][][]string{}}
	repo.EXPECT().Want(gomock.Any()).AnyTimes().Do(func(s []string) { f.wants = append(f.wants, s) })
	repo.EXPECT().WantBars(gomock.Any()).AnyTimes().Do(func(s []string) { f.wantsBars = append(f.wantsBars, s) })
	repo.EXPECT().Unwant(gomock.Any()).AnyTimes()
	repo.EXPECT().UnwantBars(gomock.Any()).AnyTimes()
	hub.EXPECT().Track(gomock.Any(), gomock.Any()).AnyTimes().Do(func(id uint64, s []string) { f.tracks[id] = append(f.tracks[id], s) })
	hub.EXPECT().TrackBars(gomock.Any(), gomock.Any()).AnyTimes().Do(func(id uint64, s []string) { f.tracksBars[id] = append(f.tracksBars[id], s) })
	hub.EXPECT().Untrack(gomock.Any(), gomock.Any()).AnyTimes()
	hub.EXPECT().UntrackBars(gomock.Any(), gomock.Any()).AnyTimes()
	hub.EXPECT().Snapshot(gomock.Any(), gomock.Any()).AnyTimes()
	f.svc = prices.NewService(repo, hub, zap.NewNop())
	return f
}

func (f *capacityFixture) used(t *testing.T) int {
	t.Helper()
	return f.svc.TakeStats().Subscriptions
}

func wantRefused(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) || (len(want) > 0 && !slices.Equal(got, want)) {
		t.Fatalf("refused %v, want %v", got, want)
	}
}

// FR-016, SC-004: prices only is still 15 symbols, 30 subscriptions.
func TestCapacity_PricesOnlyIsFifteenSymbols(t *testing.T) {
	f := newCapacity(t)
	wantRefused(t, f.svc.Subscribe(1, symbolsN("S", 15)))
	if got := f.used(t); got != 30 {
		t.Fatalf("used %d, want 30", got)
	}
	wantRefused(t, f.svc.Subscribe(2, []string{"XX"}), "XX")
	if got := f.used(t); got != 30 {
		t.Fatalf("after a refusal, used %d, want 30", got)
	}
}

// FR-010, FR-011: a candle symbol costs 3; 26 + 3 = 29 fits, then a price symbol (31) doesn't.
func TestCapacity_CandlesCostThree(t *testing.T) {
	f := newCapacity(t)
	wantRefused(t, f.svc.Subscribe(1, symbolsN("S", 13)))
	wantRefused(t, f.svc.SubscribeBars(1, []string{"TSLA"}))
	if got := f.used(t); got != 29 {
		t.Fatalf("used %d, want 29", got)
	}
	wantRefused(t, f.svc.Subscribe(2, []string{"NVDA"}), "NVDA")
	if got := f.used(t); got != 29 {
		t.Fatalf("after the refusal, used %d, want 29", got)
	}
}

// FR-011: exactly 30 is within the limit; one more candle symbol isn't.
func TestCapacity_ExactlyThirtyFits(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, symbolsN("S", 12))                    // 24
	wantRefused(t, f.svc.SubscribeBars(1, []string{"AAPL"})) // 27
	wantRefused(t, f.svc.SubscribeBars(2, []string{"NVDA"})) // 30
	if got := f.used(t); got != 30 {
		t.Fatalf("used %d, want 30", got)
	}
	wantRefused(t, f.svc.SubscribeBars(2, []string{"AMD"}), "AMD")
}

// FR-011, FR-013: one message is admitted in order; what fits is wanted and tracked, the rest
// is refused, and a later symbol already counted is still accepted for free.
func TestCapacity_PartialFitInOneMessage(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, symbolsN("S", 12))                  // 24
	wantRefused(t, f.svc.SubscribeBars(1, []string{"SA"})) // 27
	f.wants = nil

	wantRefused(t, f.svc.Subscribe(2, []string{"NEW1", "NEW2", "SB"}), "NEW2")
	if got := f.used(t); got != 29 {
		t.Fatalf("used %d, want 29", got)
	}
	if len(f.wants) != 1 || !slices.Equal(f.wants[0], []string{"NEW1"}) {
		t.Errorf("wanted upstream %v, want only [NEW1]", f.wants)
	}
	if tr := f.tracks[2]; len(tr) != 1 || !slices.Equal(tr[0], []string{"NEW1", "SB"}) {
		t.Errorf("client 2 tracks %v, want [NEW1 SB]", tr)
	}
}

// FR-013: a (symbol, channel) already counted costs nothing, for another client or the same.
func TestCapacity_AlreadyCountedIsFree(t *testing.T) {
	f := newCapacity(t)
	f.svc.SubscribeBars(1, []string{"TSLA"})
	f.svc.SubscribeBars(2, []string{"TSLA"})
	f.svc.SubscribeBars(1, []string{"TSLA"})
	if got := f.used(t); got != 3 {
		t.Fatalf("used %d, want 3", got)
	}
	if len(f.wantsBars) != 1 {
		t.Errorf("wanted bars upstream %d times, want once", len(f.wantsBars))
	}
	f.svc.Subscribe(2, []string{"TSLA"}) // the prices group is counted on its own
	if got := f.used(t); got != 5 {
		t.Fatalf("with TSLA prices too, used %d, want 5", got)
	}
}

// FR-014, FR-005: the last holder's unsubscribe or disconnect frees room at once.
func TestCapacity_ReleaseFreesRoom(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, symbolsN("S", 13))    // 26
	f.svc.Subscribe(2, []string{"SA"})       // already counted
	f.svc.SubscribeBars(3, []string{"TSLA"}) // 29
	wantRefused(t, f.svc.Subscribe(4, []string{"NEW"}), "NEW")

	f.svc.Unsubscribe(1, []string{"SA"}) // client 2 still holds SA
	wantRefused(t, f.svc.Subscribe(4, []string{"NEW"}), "NEW")
	f.svc.Unsubscribe(1, []string{"SB"})                // 27
	wantRefused(t, f.svc.Subscribe(4, []string{"NEW"})) // 29
	if got := f.used(t); got != 29 {
		t.Fatalf("used %d, want 29", got)
	}

	f.svc.Drop(3) // releases TSLA's candles: 26
	f.svc.Drop(4) // releases NEW: 24
	if got := f.used(t); got != 24 {
		t.Fatalf("after the drops, used %d, want 24", got)
	}
	wantRefused(t, f.svc.SubscribeBars(5, []string{"AMD", "AMC"})) // 30
}

// SC-004: a detail screen (prices and candles) plus 12 list rows fit together.
func TestCapacity_DetailScreenAndTwelveRowsFit(t *testing.T) {
	f := newCapacity(t)
	wantRefused(t, f.svc.Subscribe(1, symbolsN("R", 12)))
	wantRefused(t, f.svc.Subscribe(2, []string{"TSLA"}))
	wantRefused(t, f.svc.SubscribeBars(2, []string{"TSLA"}))
	if got := f.used(t); got != 29 {
		t.Fatalf("used %d, want 29", got)
	}
}

// FR-015, research R2: a 405 on the bars group undoes that group for every holder, tells them
// with the bars channel, and leaves the symbol's prices alone.
func TestReject_BarsLimitRollsBackBarsOnly(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().Want([]string{"TSLA"})
	f.expectSubscribe(1, []string{"TSLA"}, noQuotes)
	f.svc.Subscribe(1, []string{"TSLA"})
	f.repo.EXPECT().WantBars([]string{"TSLA"})
	f.hub.EXPECT().TrackBars(uint64(1), []string{"TSLA"})
	f.svc.SubscribeBars(1, []string{"TSLA"})
	f.hub.EXPECT().TrackBars(uint64(2), []string{"TSLA"})
	f.svc.SubscribeBars(2, []string{"TSLA"})

	gomock.InOrder(
		f.hub.EXPECT().UntrackBars(uint64(1), []string{"TSLA"}),
		f.hub.EXPECT().SendChannelError(uint64(1), "symbol_limit", []string{"TSLA"}, prices.ChannelBars),
		f.hub.EXPECT().UntrackBars(uint64(2), []string{"TSLA"}),
		f.hub.EXPECT().SendChannelError(uint64(2), "symbol_limit", []string{"TSLA"}, prices.ChannelBars),
		f.repo.EXPECT().UnwantBars([]string{"TSLA"}),
	)
	f.svc.Reject(prices.Rejection{Symbols: []string{"TSLA"}, Reason: prices.RejectLimit, Channel: prices.ChannelBars})

	if got := f.svc.TakeStats(); got.Subscriptions != 2 || got.BarsSymbols != 0 || got.UpstreamSymbols != 1 {
		t.Fatalf("stats = %+v, want only TSLA's prices counted (2)", got)
	}
	// The rollback released the room: TSLA's candles fit again.
	f.repo.EXPECT().WantBars([]string{"TSLA"})
	f.hub.EXPECT().TrackBars(uint64(1), []string{"TSLA"})
	wantRefused(t, f.svc.SubscribeBars(1, []string{"TSLA"}))
}

// SC-003, research R11: under any mix of subscribing, unsubscribing and dropping, the count
// equals 2 per price symbol held plus 3 per candle symbol held, and never passes 30.
func TestCapacity_RandomWalkNeverExceedsThirty(t *testing.T) {
	const seed = 20261219
	rng := rand.New(rand.NewPCG(seed, 0))
	f := newCapacity(t)
	symbols := symbolsN("R", 20)
	held := map[uint64][2]map[string]bool{} // client → [prices, bars]
	pick := func() []string {
		out := []string{}
		for range 1 + rng.IntN(4) {
			if s := symbols[rng.IntN(len(symbols))]; !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		return out
	}
	for step := range 1000 {
		id := uint64(1 + rng.IntN(5))
		if held[id][0] == nil {
			held[id] = [2]map[string]bool{{}, {}}
		}
		g := rng.IntN(2)
		syms := pick()
		switch op := rng.IntN(10); {
		case op < 6:
			var refused []string
			if g == 0 {
				refused = f.svc.Subscribe(id, syms)
			} else {
				refused = f.svc.SubscribeBars(id, syms)
			}
			for _, s := range syms {
				if !slices.Contains(refused, s) {
					held[id][g][s] = true
				}
			}
		case op < 9:
			if g == 0 {
				f.svc.Unsubscribe(id, syms)
			} else {
				f.svc.UnsubscribeBars(id, syms)
			}
			for _, s := range syms {
				delete(held[id][g], s)
			}
		default:
			f.svc.Drop(id)
			delete(held, id)
		}

		union := [2]map[string]bool{{}, {}}
		for _, h := range held {
			for g := range 2 {
				for s := range h[g] {
					union[g][s] = true
				}
			}
		}
		want := 2*len(union[0]) + 3*len(union[1])
		if got := f.used(t); got != want || got > 30 {
			t.Fatalf("seed %d, step %d: used %d, want %d (≤ 30)", seed, step, got, want)
		}
	}
}

// --- Feature 006: unavailable symbols with candles (research R6). ---

// allowBars lets a relaxed fixture take the bars-group calls too.
func (f *serviceFixture) allowBars() *serviceFixture {
	f.repo.EXPECT().WantBars(gomock.Any()).AnyTimes()
	f.repo.EXPECT().UnwantBars(gomock.Any()).AnyTimes()
	f.hub.EXPECT().TrackBars(gomock.Any(), gomock.Any()).AnyTimes()
	f.hub.EXPECT().UntrackBars(gomock.Any(), gomock.Any()).AnyTimes()
	return f
}

// FR-035: an unknown candle-only symbol joins the one snapshots call (no duplicate with the
// price symbols), and after 5 runs without it, its subscribers hear once that it's unavailable.
func TestBackfill_CandleOnlyUnknownSymbolBecomesUnavailable(t *testing.T) {
	f := newRelaxed(t, "AAPL").allowBars()
	f.svc.SubscribeBars(2, []string{"ZZZZ", "AAPL"})

	f.expectSnapshots([]string{"AAPL", "ZZZZ"}, map[string]prices.Snapshot{"AAPL": snapAt(101, ptr(100))}, nil)
	f.svc.Backfill(ctx) // AAPL priced and confirmed; ZZZZ run 1
	for range 4 {
		f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	}
	f.hub.EXPECT().Unavailable([]string{"ZZZZ"})
	for range 5 {
		f.svc.Backfill(ctx) // runs 2–5, then no call
	}
	if got := f.svc.TakeStats().Unavailable; got != 1 {
		t.Errorf("stats unavailable = %d, want 1", got)
	}
}

// R6: a known stock with candles only is confirmed by the first run and never asked again.
func TestBackfill_KnownCandleSymbolConfirmedOnce(t *testing.T) {
	f := newRelaxed(t).allowBars()
	f.svc.SubscribeBars(1, []string{"MSFT"})
	f.expectSnapshots([]string{"MSFT"}, map[string]prices.Snapshot{"MSFT": {}}, nil)
	f.svc.Backfill(ctx)
	f.svc.Backfill(ctx) // nothing to ask: no second call (the mock allows one)
}

// R6: a new candle subscription resets an unavailable symbol: it is wanted again and polled
// from zero.
func TestBackfill_CandleResubscribeResets(t *testing.T) {
	f := newRelaxed(t)
	f.repo.EXPECT().WantBars([]string{"ZZZZ"}).Times(2)
	f.hub.EXPECT().TrackBars(gomock.Any(), gomock.Any()).AnyTimes()
	f.svc.SubscribeBars(1, []string{"ZZZZ"})
	for range 5 {
		f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	}
	f.hub.EXPECT().Unavailable([]string{"ZZZZ"})
	for range 5 {
		f.svc.Backfill(ctx)
	}

	f.svc.SubscribeBars(2, []string{"ZZZZ"})
	for range 4 {
		f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
		f.svc.Backfill(ctx)
	}
	f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	f.hub.EXPECT().Unavailable([]string{"ZZZZ"})
	f.svc.Backfill(ctx)
}

// R6: Alpaca refusing a symbol's candles as invalid makes the symbol unavailable on both
// channels, said once; neither channel polls it.
func TestReject_InvalidBarsMarksBothChannels(t *testing.T) {
	f := newRelaxed(t, "ZZZZ").allowBars()
	f.svc.SubscribeBars(1, []string{"ZZZZ"})

	f.hub.EXPECT().Unavailable([]string{"ZZZZ"})
	f.svc.Reject(prices.Rejection{Symbols: []string{"ZZZZ"}, Reason: prices.RejectInvalid, Channel: prices.ChannelBars})
	f.svc.Reject(prices.Rejection{Symbols: []string{"ZZZZ"}, Reason: prices.RejectInvalid})
	f.svc.Backfill(ctx) // nothing to poll: no call
	if got := f.svc.TakeStats().Unavailable; got != 1 {
		t.Errorf("stats unavailable = %d, want 1", got)
	}
}

// R6: a new candle subscription also resets a symbol whose prices were unavailable: both
// channels are asked again and polling starts from zero.
func TestSubscribeBars_ResetsUnavailablePrices(t *testing.T) {
	f := newRelaxed(t, "ZZZZ")
	for range 5 {
		f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	}
	f.hub.EXPECT().Unavailable([]string{"ZZZZ"})
	for range 5 {
		f.svc.Backfill(ctx)
	}

	f.repo.EXPECT().WantBars([]string{"ZZZZ"})
	f.hub.EXPECT().TrackBars(uint64(2), []string{"ZZZZ"})
	f.svc.SubscribeBars(2, []string{"ZZZZ"}) // Want(ZZZZ) again is allowed by the fixture
	if got := f.svc.TakeStats().Unavailable; got != 0 {
		t.Fatalf("stats unavailable = %d, want 0 after the new subscription", got)
	}
	f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	f.svc.Backfill(ctx) // polled again
}

// --- Feature 006: applying candles (research R4, R6). ---

func candle(symbol string, kind prices.BarKind, tm time.Time) prices.Bar {
	return prices.Bar{Symbol: symbol, Kind: kind, Time: tm, Open: 1, High: 2, Low: 0.5, Close: 1.5, Volume: 10, TradeCount: 2, VWAP: 1.2}
}

// FR-003: a candle for a symbol nobody holds on the bars channel goes nowhere.
func TestApplyBar_OnlyForHeldSymbols(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().Want([]string{"AAPL"})
	f.expectSubscribe(1, []string{"AAPL"}, noQuotes)
	f.svc.Subscribe(1, []string{"AAPL"}) // prices only
	f.svc.ApplyBar(candle("AAPL", prices.BarMinute, t0))
	if got := f.svc.TakeStats(); got.Bars != 0 {
		t.Errorf("bars = %d, want 0", got.Bars)
	}
}

// FR-022, FR-024, R4: held candles are published and counted; a daily candle for an earlier
// day than one already seen is dropped; hub evictions count as dropped.
func TestApplyBar_PublishesAndDropsStaleDaily(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().WantBars([]string{"AAPL"})
	f.hub.EXPECT().TrackBars(uint64(1), []string{"AAPL"})
	f.svc.SubscribeBars(1, []string{"AAPL"})

	today := time.Date(2026, 12, 18, 5, 0, 0, 0, time.UTC)
	gomock.InOrder(
		f.hub.EXPECT().PublishBar(candle("AAPL", prices.BarMinute, t0)).Return(1),
		f.hub.EXPECT().PublishBar(candle("AAPL", prices.BarDaily, today)).Return(0),
		f.hub.EXPECT().PublishBar(candle("AAPL", prices.BarDaily, today)).Return(0), // same day, newer version
	)
	f.svc.ApplyBar(candle("AAPL", prices.BarMinute, t0))
	f.svc.ApplyBar(candle("AAPL", prices.BarDaily, today))
	f.svc.ApplyBar(candle("AAPL", prices.BarDaily, today))
	f.svc.ApplyBar(candle("AAPL", prices.BarDaily, today.AddDate(0, 0, -1))) // stale

	if got := f.svc.TakeStats(); got.Bars != 3 || got.Dropped != 2 {
		t.Errorf("stats = %+v, want 3 bars and 2 dropped (1 evicted, 1 stale day)", got)
	}
}

// R6: a candle proves the symbol exists: it's confirmed (no more snapshots for it) and no
// longer unavailable.
func TestApplyBar_ConfirmsAndClearsUnavailable(t *testing.T) {
	f := newRelaxed(t).allowBars()
	f.hub.EXPECT().PublishBar(gomock.Any()).AnyTimes()
	f.svc.SubscribeBars(1, []string{"ZZZZ"})
	for range 5 {
		f.expectSnapshots([]string{"ZZZZ"}, noneSnap, nil)
	}
	f.hub.EXPECT().Unavailable([]string{"ZZZZ"})
	for range 5 {
		f.svc.Backfill(ctx)
	}

	f.svc.ApplyBar(candle("ZZZZ", prices.BarMinute, t0))
	if got := f.svc.TakeStats(); got.Unavailable != 0 {
		t.Errorf("unavailable = %d, want 0", got.Unavailable)
	}
	f.svc.Backfill(ctx) // confirmed: no call
}
