package prices_test

import (
	"context"
	"fmt"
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

// FR-004 (owner decision 2026-12-20), research R2: 30 distinct symbols stream on trades; past
// that a new symbol is accepted and tracked but not wanted upstream (it is priced from the
// snapshots API instead), so nothing is refused.
func TestSubscribe_CapsDistinctSymbols(t *testing.T) {
	f := newStrict(t)
	thirty := numbered("S", 30)
	f.repo.EXPECT().Want(thirty)
	f.expectSubscribe(1, thirty, noQuotes)
	if refused := f.svc.Subscribe(1, thirty); len(refused) != 0 {
		t.Fatalf("refused %v of the first 30", refused)
	}

	f.expectSubscribe(2, []string{"S01", "XX"}, noQuotes) // no Want for XX: the mock is strict
	if refused := f.svc.Subscribe(2, []string{"S01", "XX"}); len(refused) != 0 {
		t.Fatalf("refused %v, want none", refused)
	}
}

// numbered is prefix01, prefix02, … prefixNN.
func numbered(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%02d", prefix, i+1)
	}
	return out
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

// FR-008 (owner decision 2026-12-20), research R2: a limit rejection on prices moves the
// symbols to the API poll; their clients keep them and hear nothing.
func TestReject_LimitDemotesToPolled(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().Want([]string{"AAPL", "MSFT"})
	f.expectSubscribe(1, []string{"AAPL", "MSFT"}, noQuotes)
	f.svc.Subscribe(1, []string{"AAPL", "MSFT"})
	f.expectSubscribe(2, []string{"MSFT"}, noQuotes)
	f.svc.Subscribe(2, []string{"MSFT"})

	f.repo.EXPECT().Unwant([]string{"MSFT"}) // no hub call: no error, no untrack
	f.svc.Reject(prices.Rejection{Symbols: []string{"MSFT"}, Reason: prices.RejectLimit})
	if st := f.svc.TakeStats(); st.Subscriptions != 1 || st.UpstreamSymbols != 1 || st.Polled != 1 {
		t.Fatalf("stats = %+v, want AAPL streamed and MSFT polled", st)
	}

	// MSFT is priced from the snapshots API, and still published to both clients' trackers.
	f.expectSnapshots([]string{"AAPL", "MSFT"}, map[string]prices.Snapshot{"MSFT": snapFor("MSFT", 410, 0, nil)}, nil)
	f.hub.EXPECT().Publish(gomock.Any()).Do(func(q prices.Quote) {
		if q.Symbol != "MSFT" || q.Price != 410 || q.Source != prices.SourceAPI {
			t.Errorf("published %+v, want MSFT 410 from the api", q)
		}
	})
	f.svc.Backfill(ctx)
}

// snapFor is a snapshot of sym's trade at t0+d.
func snapFor(sym string, price float64, d time.Duration, prevClose *float64) prices.Snapshot {
	return prices.Snapshot{
		Trade:         &prices.Trade{Symbol: sym, Price: price, Time: at(d), Source: prices.SourceAPI},
		PreviousClose: prevClose,
	}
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

// --- Feature 006: capacity in subscriptions (research R2, data-model.md Capacity; owner
// decision 2026-12-20: prices are trades only, cost 1; quotes cost 1; candles cost 3). ---

// capacityFixture accepts every repository and hub call and records the upstream wants.
type capacityFixture struct {
	svc                           prices.Service
	wants, wantsBars, wantsQuotes [][]string
	tracks, tracksBars            map[uint64][][]string
}

func newCapacity(t *testing.T) *capacityFixture {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo, hub := mocks.NewMockRepository(ctrl), mocks.NewMockHub(ctrl)
	f := &capacityFixture{tracks: map[uint64][][]string{}, tracksBars: map[uint64][][]string{}}
	repo.EXPECT().Want(gomock.Any()).AnyTimes().Do(func(s []string) { f.wants = append(f.wants, s) })
	repo.EXPECT().WantBars(gomock.Any()).AnyTimes().Do(func(s []string) { f.wantsBars = append(f.wantsBars, s) })
	repo.EXPECT().WantQuotes(gomock.Any()).AnyTimes().Do(func(s []string) { f.wantsQuotes = append(f.wantsQuotes, s) })
	repo.EXPECT().Unwant(gomock.Any()).AnyTimes()
	repo.EXPECT().UnwantBars(gomock.Any()).AnyTimes()
	repo.EXPECT().UnwantQuotes(gomock.Any()).AnyTimes()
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

func wantWants(t *testing.T, what string, got [][]string, want ...[]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s wanted upstream %v, want %v", what, got, want)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("%s wanted upstream %v, want %v", what, got, want)
		}
	}
}

// FR-016, SC-004: prices only is 30 symbols, 30 subscriptions.
func TestCapacity_PricesOnlyIsThirtySymbols(t *testing.T) {
	f := newCapacity(t)
	wantRefused(t, f.svc.Subscribe(1, numbered("S", 30)))
	if got := f.used(t); got != 30 {
		t.Fatalf("used %d, want 30", got)
	}
	wantWants(t, "prices", f.wants, numbered("S", 30))
}

// Owner decision 2026-12-20: a price symbol past the limit is accepted and tracked, not
// wanted upstream, and counted as polled.
func TestCapacity_PastThirtyIsPolledNotRefused(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, numbered("S", 30))
	f.wants = nil

	wantRefused(t, f.svc.Subscribe(2, []string{"S01", "XX"}))
	if len(f.wants) != 0 {
		t.Errorf("wanted %v upstream, want nothing", f.wants)
	}
	if tr := f.tracks[2]; len(tr) != 1 || !slices.Equal(tr[0], []string{"S01", "XX"}) {
		t.Errorf("client 2 tracks %v, want [S01 XX]", tr)
	}
	if st := f.svc.TakeStats(); st.Subscriptions != 30 || st.UpstreamSymbols != 30 || st.Polled != 1 {
		t.Errorf("stats = %+v, want 30 streamed and 1 polled", st)
	}
}

// FR-010, FR-011: a candle symbol costs 3; 27 + 3 = 30 fits, then more candles don't.
func TestCapacity_CandlesCostThree(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, numbered("S", 27))
	wantRefused(t, f.svc.SubscribeBars(1, []string{"TSLA"}))
	if got := f.used(t); got != 30 {
		t.Fatalf("used %d, want 30", got)
	}
	wantRefused(t, f.svc.SubscribeBars(2, []string{"NVDA"}), "NVDA")
	wantRefused(t, f.svc.Subscribe(2, []string{"NVDA"})) // prices are polled, never refused
	if got := f.used(t); got != 30 {
		t.Fatalf("after the refusal, used %d, want 30", got)
	}
}

// Owner decision 2026-12-20: a quotes symbol costs 1, and past the limit it is refused.
func TestCapacity_QuotesCostOne(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, numbered("S", 28))
	wantRefused(t, f.svc.SubscribeQuotes(1, []string{"S01", "S02", "S03"}), "S03")
	if got := f.used(t); got != 30 {
		t.Fatalf("used %d, want 30", got)
	}
	wantWants(t, "quotes", f.wantsQuotes, []string{"S01", "S02"})
	if st := f.svc.TakeStats(); st.QuotesSymbols != 2 {
		t.Errorf("quotes symbols = %d, want 2", st.QuotesSymbols)
	}
}

// FR-011, FR-013: one message is admitted in order; what fits is wanted and tracked, the rest
// is refused, and a later symbol already counted is still accepted for free.
func TestCapacity_PartialFitInOneMessage(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, numbered("S", 24))
	f.svc.SubscribeBars(1, []string{"AAPL"}) // 27
	f.wantsBars = nil

	wantRefused(t, f.svc.SubscribeBars(2, []string{"NEW1", "NEW2", "AAPL"}), "NEW2")
	if got := f.used(t); got != 30 {
		t.Fatalf("used %d, want 30", got)
	}
	wantWants(t, "bars", f.wantsBars, []string{"NEW1"})
	if tr := f.tracksBars[2]; len(tr) != 1 || !slices.Equal(tr[0], []string{"NEW1", "AAPL"}) {
		t.Errorf("client 2 tracks candles %v, want [NEW1 AAPL]", tr)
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
	wantWants(t, "bars", f.wantsBars, []string{"TSLA"})
	f.svc.Subscribe(2, []string{"TSLA"}) // each channel is counted on its own
	f.svc.SubscribeQuotes(2, []string{"TSLA"})
	f.svc.SubscribeQuotes(1, []string{"TSLA"})
	if got := f.used(t); got != 5 {
		t.Fatalf("with TSLA prices and quotes too, used %d, want 5", got)
	}
}

// FR-014, owner decision 2026-12-20: freed room goes to polled symbols, first come first
// served; a polled symbol unsubscribed before then is not wanted.
func TestCapacity_ReleasePromotesPolled(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, numbered("S", 30))
	f.svc.Subscribe(2, []string{"P1"})
	f.svc.Subscribe(3, []string{"P2", "P3"})
	f.wants = nil

	f.svc.Unsubscribe(1, []string{"S01"})
	wantWants(t, "prices", f.wants, []string{"P1"})
	f.svc.Unsubscribe(3, []string{"P2"}) // still polled: nothing upstream changes
	f.svc.Unsubscribe(1, []string{"S02", "S03"})
	wantWants(t, "prices", f.wants, []string{"P1"}, []string{"P3"})
	if st := f.svc.TakeStats(); st.Subscriptions != 29 || st.Polled != 0 || st.UpstreamSymbols != 29 {
		t.Fatalf("stats = %+v, want 29 streamed, none polled", st)
	}
}

// FR-014, FR-005: releasing candles or quotes, by unsubscribe or disconnect, promotes too.
func TestCapacity_CandleAndQuoteReleasePromote(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, numbered("S", 26))
	f.svc.SubscribeBars(2, []string{"TSLA"})  // 29
	f.svc.SubscribeQuotes(3, []string{"S01"}) // 30
	f.svc.Subscribe(4, []string{"P1", "P2", "P3", "P4"})
	f.wants = nil

	f.svc.UnsubscribeBars(2, []string{"TSLA"})
	wantWants(t, "prices", f.wants, []string{"P1", "P2", "P3"})
	f.svc.Drop(3) // its quotes on S01
	wantWants(t, "prices", f.wants, []string{"P1", "P2", "P3"}, []string{"P4"})
	if got := f.used(t); got != 30 {
		t.Fatalf("used %d, want 30", got)
	}
}

// Owner decision 2026-12-20: quotes are released by UnsubscribeQuotes, by unsubscribing the
// symbol's prices, and by a disconnect.
func TestCapacity_QuotesReleased(t *testing.T) {
	f := newCapacity(t)
	f.svc.Subscribe(1, []string{"AAPL", "MSFT"})
	f.svc.SubscribeQuotes(1, []string{"AAPL", "MSFT"})
	f.svc.UnsubscribeQuotes(1, []string{"MSFT"})
	if got := f.used(t); got != 3 {
		t.Fatalf("after UnsubscribeQuotes, used %d, want 3", got)
	}
	f.svc.Unsubscribe(1, []string{"AAPL"})
	if st := f.svc.TakeStats(); st.Subscriptions != 1 || st.QuotesSymbols != 0 {
		t.Fatalf("after unsubscribing AAPL, stats = %+v, want only MSFT's prices", st)
	}
	f.svc.Subscribe(2, []string{"NVDA"})
	f.svc.SubscribeQuotes(2, []string{"NVDA"})
	f.svc.Drop(2)
	if got := f.used(t); got != 1 {
		t.Fatalf("after the drop, used %d, want 1", got)
	}
}

// SC-004: a detail screen (prices, quotes and candles: 5) plus 25 list rows fit together.
func TestCapacity_DetailScreenAndRowsFit(t *testing.T) {
	f := newCapacity(t)
	wantRefused(t, f.svc.Subscribe(1, numbered("R", 25)))
	wantRefused(t, f.svc.Subscribe(2, []string{"TSLA"}))
	wantRefused(t, f.svc.SubscribeQuotes(2, []string{"TSLA"}))
	wantRefused(t, f.svc.SubscribeBars(2, []string{"TSLA"}))
	if st := f.svc.TakeStats(); st.Subscriptions != 30 || st.Polled != 0 {
		t.Fatalf("stats = %+v, want 30 used and nothing polled", st)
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

	if got := f.svc.TakeStats(); got.Subscriptions != 1 || got.BarsSymbols != 0 || got.UpstreamSymbols != 1 {
		t.Fatalf("stats = %+v, want only TSLA's prices counted (1)", got)
	}
	// The rollback released the room: TSLA's candles fit again.
	f.repo.EXPECT().WantBars([]string{"TSLA"})
	f.hub.EXPECT().TrackBars(uint64(1), []string{"TSLA"})
	wantRefused(t, f.svc.SubscribeBars(1, []string{"TSLA"}))
}

// Owner decision 2026-12-20: a 405 on quotes undoes quotes for every holder, tells them with
// the quotes channel, and leaves the symbol's prices alone.
func TestReject_QuotesLimitRollsBackQuotesOnly(t *testing.T) {
	f := newStrict(t)
	f.repo.EXPECT().Want([]string{"TSLA"})
	f.expectSubscribe(1, []string{"TSLA"}, noQuotes)
	f.svc.Subscribe(1, []string{"TSLA"})
	f.repo.EXPECT().WantQuotes([]string{"TSLA"})
	wantRefused(t, f.svc.SubscribeQuotes(1, []string{"TSLA"}))
	wantRefused(t, f.svc.SubscribeQuotes(2, []string{"TSLA"}))

	gomock.InOrder(
		f.hub.EXPECT().SendChannelError(uint64(1), "symbol_limit", []string{"TSLA"}, prices.ChannelQuotes),
		f.hub.EXPECT().SendChannelError(uint64(2), "symbol_limit", []string{"TSLA"}, prices.ChannelQuotes),
		f.repo.EXPECT().UnwantQuotes([]string{"TSLA"}),
	)
	f.svc.Reject(prices.Rejection{Symbols: []string{"TSLA"}, Reason: prices.RejectLimit, Channel: prices.ChannelQuotes})

	if got := f.svc.TakeStats(); got.Subscriptions != 1 || got.QuotesSymbols != 0 || got.UpstreamSymbols != 1 {
		t.Fatalf("stats = %+v, want only TSLA's prices counted (1)", got)
	}
	f.repo.EXPECT().WantQuotes([]string{"TSLA"}) // the room is back
	wantRefused(t, f.svc.SubscribeQuotes(1, []string{"TSLA"}))
}

// Owner decision 2026-12-20: a polled symbol is asked for on every backfill run; only a newer
// trade is published, and once promoted it leaves the poll.
func TestBackfill_PolledSymbolAskedEveryRun(t *testing.T) {
	thirty := numbered("S", 30)
	f := newRelaxed(t, thirty...)
	f.svc.Subscribe(2, []string{"AAPL"}) // polled
	first := map[string]prices.Snapshot{"AAPL": snapFor("AAPL", 101, 0, ptr(100))}
	for _, s := range thirty {
		first[s] = snapFor(s, 50, 0, ptr(49))
	}
	f.expectSnapshots(append([]string{"AAPL"}, thirty...), first, nil)
	f.svc.Backfill(ctx)
	f.published = nil

	same := snapFor("AAPL", 101, 0, ptr(100))
	same.Quote = &prices.QuoteTick{Symbol: "AAPL", Bid: 100.9, Ask: 101.1, Time: at(time.Second), Source: prices.SourceAPI}
	f.expectSnapshots([]string{"AAPL"}, map[string]prices.Snapshot{"AAPL": same}, nil)
	f.svc.Backfill(ctx)
	if len(f.published) != 0 {
		t.Fatalf("an unchanged trade published %+v, want nothing", f.published)
	}

	f.expectSnapshots([]string{"AAPL"}, map[string]prices.Snapshot{"AAPL": snapFor("AAPL", 102, time.Second, ptr(100))}, nil)
	f.svc.Backfill(ctx)
	if len(f.published) != 1 || f.published[0].Price != 102 || f.published[0].Source != prices.SourceAPI {
		t.Fatalf("published %+v, want AAPL 102 from the api", f.published)
	}

	f.svc.Unsubscribe(1, []string{"S01"}) // AAPL is promoted to the stream
	f.svc.Backfill(ctx)                   // nothing missing: no call (the mock allows none)
}

// FR-018: a polled symbol that became unavailable is not wanted upstream when resubscribed.
func TestSubscribe_PolledUnavailableNotWanted(t *testing.T) {
	f := newStrict(t)
	thirty := numbered("S", 30)
	f.repo.EXPECT().Want(thirty)
	f.expectSubscribe(1, thirty, noQuotes)
	f.svc.Subscribe(1, thirty)
	f.expectSubscribe(2, []string{"XX"}, noQuotes)
	f.svc.Subscribe(2, []string{"XX"})

	f.repo.EXPECT().Snapshots(gomock.Any(), gomock.Any()).Return(noneSnap, nil).Times(unavailableRuns)
	f.hub.EXPECT().Unavailable(gomock.Any())
	for range unavailableRuns {
		f.svc.Backfill(ctx)
	}

	f.expectSubscribe(3, []string{"XX"}, noQuotes) // no Want: XX is still polled
	f.svc.Subscribe(3, []string{"XX"})
}

const unavailableRuns = 5

// SC-003, research R11: under any mix of subscribing, unsubscribing and dropping on all three
// channels, the count equals 1 per streamed price symbol, 1 per quotes symbol and 3 per candle
// symbol; it never passes 30; and a price symbol is polled only while no room is left.
func TestCapacity_RandomWalkNeverExceedsThirty(t *testing.T) {
	const seed = 20261219
	rng := rand.New(rand.NewPCG(seed, 0))
	f := newCapacity(t)
	symbols := numbered("R", 40)
	held := map[uint64][3]map[string]bool{} // client → [prices, bars, quotes]
	pick := func() []string {
		out := []string{}
		for range 1 + rng.IntN(6) {
			if s := symbols[rng.IntN(len(symbols))]; !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		return out
	}
	for step := range 2000 {
		id := uint64(1 + rng.IntN(5))
		if held[id][0] == nil {
			held[id] = [3]map[string]bool{{}, {}, {}}
		}
		g := rng.IntN(3)
		syms := pick()
		switch op := rng.IntN(10); {
		case op < 6:
			var refused []string
			switch g {
			case 0:
				refused = f.svc.Subscribe(id, syms)
			case 1:
				refused = f.svc.SubscribeBars(id, syms)
			case 2:
				refused = f.svc.SubscribeQuotes(id, syms)
			}
			if g == 0 && len(refused) > 0 {
				t.Fatalf("seed %d, step %d: prices refused %v", seed, step, refused)
			}
			for _, s := range syms {
				if !slices.Contains(refused, s) {
					held[id][g][s] = true
				}
			}
		case op < 9:
			switch g {
			case 0:
				f.svc.Unsubscribe(id, syms)
				for _, s := range syms {
					delete(held[id][2], s) // unsubscribing prices releases quotes too
				}
			case 1:
				f.svc.UnsubscribeBars(id, syms)
			case 2:
				f.svc.UnsubscribeQuotes(id, syms)
			}
			for _, s := range syms {
				delete(held[id][g], s)
			}
		default:
			f.svc.Drop(id)
			delete(held, id)
		}

		union := [3]map[string]bool{{}, {}, {}}
		for _, h := range held {
			for g := range 3 {
				for s := range h[g] {
					union[g][s] = true
				}
			}
		}
		st := f.svc.TakeStats()
		switch {
		case st.UpstreamSymbols+st.Polled != len(union[0]) || st.BarsSymbols != len(union[1]) || st.QuotesSymbols != len(union[2]):
			t.Fatalf("seed %d, step %d: stats %+v, want %d prices, %d bars, %d quotes",
				seed, step, st, len(union[0]), len(union[1]), len(union[2]))
		case st.Subscriptions != st.UpstreamSymbols+st.QuotesSymbols+3*st.BarsSymbols || st.Subscriptions > 30:
			t.Fatalf("seed %d, step %d: used %d, stats %+v (≤ 30)", seed, step, st.Subscriptions, st)
		case st.Polled > 0 && st.Subscriptions != 30:
			t.Fatalf("seed %d, step %d: %d polled with room left (used %d)", seed, step, st.Polled, st.Subscriptions)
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
