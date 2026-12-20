package prices

//go:generate go tool mockgen -source=service.go -destination=mocks/service_mock.go -package=mocks

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"
)

// unavailableAfter is how many completed backfill runs a symbol may go without a price (FR-018).
const unavailableAfter = 5

// maxUpstreamSubscriptions is Alpaca's limit, counted per symbol per channel and shared by
// every client (feature 006 research R2).
const maxUpstreamSubscriptions = 30

// cost is how many upstream subscriptions one symbol takes on a channel group: trades for
// prices, quotes for quotes (owner decision 2026-12-20), and bars, updatedBars and dailyBars
// for bars.
func cost(ch Channel) int {
	if ch == ChannelBars {
		return 3
	}
	return 1
}

// Service holds the price of every subscribed symbol and decides what clients receive.
// All methods are safe for concurrent use.
type Service interface {
	// Subscribe adds symbols for a client and sends it a snapshot of those with a price. A
	// symbol past the upstream limit is polled from the snapshots API until room frees, so
	// refused is always empty (owner decision 2026-12-20).
	Subscribe(clientID uint64, symbols []string) (refused []string)
	// Unsubscribe removes symbols, and the client's quotes on them.
	Unsubscribe(clientID uint64, symbols []string)
	// SubscribeQuotes adds symbols' live bid and ask for a client and returns the symbols
	// refused because the upstream limit is reached. Quote ticks reach the client through its
	// price subscription.
	SubscribeQuotes(clientID uint64, symbols []string) (refused []string)
	// UnsubscribeQuotes removes quotes symbols; ones the client doesn't hold are ignored.
	UnsubscribeQuotes(clientID uint64, symbols []string)
	// SubscribeBars adds symbols' candles for a client and returns the symbols refused
	// because the upstream limit is reached. No snapshot is sent.
	SubscribeBars(clientID uint64, symbols []string) (refused []string)
	// UnsubscribeBars removes candle symbols; ones the client doesn't hold are ignored.
	UnsubscribeBars(clientID uint64, symbols []string)
	// Drop unsubscribes everything a client holds, on every channel (it disconnected).
	Drop(clientID uint64)
	// Apply and ApplyQuote take a trade or quote from the stream or the backfill.
	Apply(t Trade)
	ApplyQuote(q QuoteTick)
	// ApplyBar takes a candle from the stream (feature 006).
	ApplyBar(b Bar)
	// Backfill fills missing prices and previous closes with one snapshots call.
	Backfill(ctx context.Context)
	// Reject handles symbols the upstream refused.
	Reject(r Rejection)
	// SetStatus records the upstream state and tells clients when it changes.
	SetStatus(s Status)
	// TakeStats returns the counters since the last call and resets them.
	TakeStats() Stats
}

// Stats is one minute of activity, for the periodic log line.
type Stats struct {
	Trades          int
	Quotes          int
	Dropped         int
	Bars            int // candles applied
	BackfillCalls   int
	BackfillSymbols int
	Unavailable     int // symbols unavailable now
	UpstreamSymbols int // price symbols streamed (trades) now
	Polled          int // price symbols polled from the snapshots API now, waiting for room
	QuotesSymbols   int // symbols subscribed upstream on the quotes group now
	BarsSymbols     int // symbols subscribed upstream on the bars group now
	Subscriptions   int // upstream subscriptions in use now, out of maxUpstreamSubscriptions
}

// priceState is one subscribed symbol (data-model.md PriceState).
type priceState struct {
	price            float64
	hasPrice         bool
	basis            Basis
	source           Source
	asOf             time.Time
	bid, ask         *float64
	quoteAsOf        time.Time
	previousClose    *float64
	prevCloseFetched bool
	attempts         int
	unavailable      bool
	refs             int
	streamed         bool // wanted on the trades group; false: polled from the snapshots API
}

// barState is one symbol subscribed on the bars group (data-model.md barState).
type barState struct {
	refs        int
	confirmed   bool      // a candle arrived, or a snapshots response included the symbol (R6)
	attempts    int       // completed backfill runs without it while unconfirmed
	unavailable bool      // kept equal to the symbol's priceState.unavailable when both exist
	lastDaily   time.Time // the latest daily candle's day seen (R4)
}

type service struct {
	repo Repository
	hub  Hub
	log  *zap.Logger

	// mu guards everything below. Calls into the hub and repository made under it only touch
	// in-memory state (no I/O), so holding it keeps quotes published in order.
	mu           sync.Mutex
	symbols      map[string]*priceState
	clients      map[uint64]map[string]bool
	polled       []string       // price symbols not streamed, first come first served for room
	quotes       map[string]int // refs per symbol on the quotes group
	quoteClients map[uint64]map[string]bool
	bars         map[string]*barState
	barClients   map[uint64]map[string]bool
	used         int // upstream subscriptions held: Σ cost over streamed, quotes and bars
	status       Status
	stats        Stats
}

func NewService(repo Repository, hub Hub, log *zap.Logger) Service {
	return &service{
		repo:         repo,
		hub:          hub,
		log:          log,
		symbols:      map[string]*priceState{},
		clients:      map[uint64]map[string]bool{},
		quotes:       map[string]int{},
		quoteClients: map[uint64]map[string]bool{},
		bars:         map[string]*barState{},
		barClients:   map[uint64]map[string]bool{},
		status:       StatusLive,
	}
}

func (s *service) Subscribe(clientID uint64, symbols []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	held := s.clients[clientID]
	if held == nil {
		held = map[string]bool{}
		s.clients[clientID] = held
	}
	var added, newUpstream, barsAgain []string
	snapshot := []Quote{}
	for _, sym := range symbols {
		st := s.symbols[sym]
		if !held[sym] {
			if st == nil {
				st = &priceState{}
				s.symbols[sym] = st
				if st.streamed = s.charge(ChannelPrices); st.streamed {
					newUpstream = append(newUpstream, sym)
				} else {
					s.polled = append(s.polled, sym) // owner decision 2026-12-20
				}
			}
			st.refs++
			held[sym] = true
			added = append(added, sym)
		}
		if st.unavailable {
			// FR-018: a new subscription, from any client, starts polling again. Asking the
			// stream again covers a symbol it dropped after a rejection.
			st.unavailable, st.attempts = false, 0
			if st.streamed {
				newUpstream = append(newUpstream, sym)
			}
		}
		if b := s.bars[sym]; b != nil && b.unavailable { // unavailable is per symbol (R6)
			b.unavailable, b.attempts = false, 0
			barsAgain = append(barsAgain, sym)
		}
		if st.hasPrice {
			snapshot = append(snapshot, st.quote(sym))
		}
	}
	if len(newUpstream) > 0 {
		s.repo.Want(newUpstream)
	}
	if len(barsAgain) > 0 {
		s.repo.WantBars(barsAgain)
	}
	if len(added) > 0 {
		s.hub.Track(clientID, added)
	}
	s.hub.Snapshot(clientID, snapshot)
	return nil
}

// charge takes ch's cost from the room left, and reports false when it doesn't fit.
func (s *service) charge(ch Channel) bool {
	if s.used+cost(ch) > maxUpstreamSubscriptions {
		return false
	}
	s.used += cost(ch)
	return true
}

func (s *service) SubscribeBars(clientID uint64, symbols []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	held := s.barClients[clientID]
	if held == nil {
		held = map[string]bool{}
		s.barClients[clientID] = held
	}
	var added, newUpstream, refused, pricesAgain []string
	for _, sym := range symbols {
		st := s.bars[sym]
		if !held[sym] {
			if st == nil {
				if !s.charge(ChannelBars) {
					refused = append(refused, sym)
					continue
				}
				st = &barState{}
				s.bars[sym] = st
				newUpstream = append(newUpstream, sym)
			}
			st.refs++
			held[sym] = true
			added = append(added, sym)
		}
		if st.unavailable {
			// R6: a new subscription on either channel starts checking again.
			st.unavailable, st.attempts = false, 0
			newUpstream = append(newUpstream, sym)
		}
		if p := s.symbols[sym]; p != nil && p.unavailable {
			p.unavailable, p.attempts = false, 0
			if p.streamed {
				pricesAgain = append(pricesAgain, sym)
			}
		}
	}
	if len(pricesAgain) > 0 {
		s.repo.Want(pricesAgain)
	}
	if len(newUpstream) > 0 {
		s.repo.WantBars(newUpstream)
	}
	if len(added) > 0 {
		s.hub.TrackBars(clientID, added)
	}
	return refused
}

func (s *service) UnsubscribeBars(clientID uint64, symbols []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsubscribeBars(clientID, symbols)
	s.promote()
}

func (s *service) SubscribeQuotes(clientID uint64, symbols []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	held := s.quoteClients[clientID]
	if held == nil {
		held = map[string]bool{}
		s.quoteClients[clientID] = held
	}
	var newUpstream, refused []string
	for _, sym := range symbols {
		if held[sym] {
			continue
		}
		if s.quotes[sym] == 0 {
			if !s.charge(ChannelQuotes) {
				refused = append(refused, sym)
				continue
			}
			newUpstream = append(newUpstream, sym)
		}
		s.quotes[sym]++
		held[sym] = true
	}
	if len(newUpstream) > 0 {
		s.repo.WantQuotes(newUpstream)
	}
	return refused
}

func (s *service) UnsubscribeQuotes(clientID uint64, symbols []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsubscribeQuotes(clientID, symbols)
	s.promote()
}

// unsubscribeQuotes removes quotes symbols the client holds; the last holder releases the
// cost and unwants them upstream.
func (s *service) unsubscribeQuotes(clientID uint64, symbols []string) {
	held := s.quoteClients[clientID]
	var gone []string
	for _, sym := range symbols {
		if !held[sym] {
			continue
		}
		delete(held, sym)
		if s.quotes[sym]--; s.quotes[sym] == 0 {
			delete(s.quotes, sym)
			s.used -= cost(ChannelQuotes)
			gone = append(gone, sym)
		}
	}
	if len(gone) > 0 {
		s.repo.UnwantQuotes(gone)
	}
}

// promote moves polled price symbols to the stream, first come first served, while room is
// left. It runs after every unsubscribe and disconnect, not after a rejection, so a lower
// real limit doesn't bounce symbols between the two.
func (s *service) promote() {
	var moved []string
	for len(s.polled) > 0 && s.charge(ChannelPrices) {
		sym := s.polled[0]
		s.polled = s.polled[1:]
		s.symbols[sym].streamed = true
		moved = append(moved, sym)
	}
	if len(moved) > 0 {
		s.repo.Want(moved)
	}
}

// unsubscribeBars removes candle symbols the client holds; the last holder releases the cost
// and unwants the symbol upstream.
func (s *service) unsubscribeBars(clientID uint64, symbols []string) {
	held := s.barClients[clientID]
	var removed, gone []string
	for _, sym := range symbols {
		if !held[sym] {
			continue
		}
		delete(held, sym)
		removed = append(removed, sym)
		if st := s.bars[sym]; st != nil {
			if st.refs--; st.refs == 0 {
				delete(s.bars, sym)
				s.used -= cost(ChannelBars)
				gone = append(gone, sym)
			}
		}
	}
	if len(removed) > 0 {
		s.hub.UntrackBars(clientID, removed)
	}
	if len(gone) > 0 {
		s.repo.UnwantBars(gone)
	}
}

func (s *service) Unsubscribe(clientID uint64, symbols []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsubscribe(clientID, symbols)
	s.promote()
}

func (s *service) Drop(clientID uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsubscribe(clientID, slices.Sorted(maps.Keys(s.clients[clientID])))
	delete(s.clients, clientID)
	s.unsubscribeQuotes(clientID, slices.Sorted(maps.Keys(s.quoteClients[clientID])))
	delete(s.quoteClients, clientID)
	s.unsubscribeBars(clientID, slices.Sorted(maps.Keys(s.barClients[clientID])))
	delete(s.barClients, clientID)
	s.promote()
}

// unsubscribe removes symbols the client holds, and its quotes on them; a symbol's last
// subscriber unwants it upstream, or takes it off the poll.
func (s *service) unsubscribe(clientID uint64, symbols []string) {
	held := s.clients[clientID]
	var removed, gone []string
	for _, sym := range symbols {
		if !held[sym] {
			continue // unknown symbols are ignored
		}
		delete(held, sym)
		removed = append(removed, sym)
		if st := s.symbols[sym]; st != nil {
			if st.refs--; st.refs == 0 {
				delete(s.symbols, sym)
				if st.streamed {
					s.used -= cost(ChannelPrices)
					gone = append(gone, sym)
				} else if i := slices.Index(s.polled, sym); i >= 0 {
					s.polled = slices.Delete(s.polled, i, i+1)
				}
			}
		}
	}
	if len(removed) > 0 {
		s.hub.Untrack(clientID, removed)
	}
	if len(gone) > 0 {
		s.repo.Unwant(gone)
	}
	s.unsubscribeQuotes(clientID, symbols)
}

func (s *service) Apply(t Trade) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats.Trades++
	s.applyTrade(t)
}

func (s *service) ApplyQuote(q QuoteTick) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats.Quotes++
	s.applyQuote(q)
}

// ApplyBar publishes a candle to the symbol's candle subscribers (feature 006 research R4).
func (s *service) ApplyBar(b Bar) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.bars[b.Symbol]
	if st == nil {
		return
	}
	s.markAvailable(b.Symbol)
	if b.Kind == BarDaily {
		if b.Time.Before(st.lastDaily) { // an earlier day than one already seen
			s.stats.Dropped++
			return
		}
		st.lastDaily = b.Time
	}
	s.stats.Bars++
	s.stats.Dropped += s.hub.PublishBar(b)
}

// applyTrade is research R6's trade rule. It reports whether a quote was published.
func (s *service) applyTrade(t Trade) bool {
	st := s.symbols[t.Symbol]
	if st == nil {
		return false
	}
	if st.hasPrice && t.Time.Before(st.asOf) {
		s.stats.Dropped++
		return false
	}
	st.price, st.basis, st.source, st.asOf, st.hasPrice = t.Price, BasisTrade, t.Source, t.Time, true
	s.markAvailable(t.Symbol)
	s.hub.Publish(st.quote(t.Symbol))
	return true
}

// applyQuote is research R6's quote rule: bid and ask always follow the newest quote; the
// price follows the midpoint only until the first trade.
func (s *service) applyQuote(q QuoteTick) bool {
	st := s.symbols[q.Symbol]
	if st == nil {
		return false
	}
	if q.Time.Before(st.quoteAsOf) {
		s.stats.Dropped++
		return false
	}
	st.bid, st.ask, st.quoteAsOf = side(q.Bid), side(q.Ask), q.Time
	if mid, ok := midpoint(q.Bid, q.Ask); ok && st.basis != BasisTrade && (!st.hasPrice || !q.Time.Before(st.asOf)) {
		st.price, st.basis, st.source, st.asOf, st.hasPrice = mid, BasisQuote, q.Source, q.Time, true
		s.markAvailable(q.Symbol)
	}
	if !st.hasPrice {
		return false
	}
	s.hub.Publish(st.quote(q.Symbol))
	return true
}

func (s *service) Backfill(ctx context.Context) {
	s.mu.Lock()
	ask := map[string]bool{}
	for sym, st := range s.symbols {
		if !st.unavailable && (!st.streamed || !st.hasPrice || !st.prevCloseFetched) {
			ask[sym] = true // a polled symbol is asked every run (owner decision 2026-12-20)
		}
	}
	for sym, b := range s.bars { // feature 006 R6: candle symbols not yet known to exist
		if !b.unavailable && !b.confirmed {
			ask[sym] = true
		}
	}
	s.mu.Unlock()
	if len(ask) == 0 {
		return // SC-003: nothing to fill, no call
	}
	missing := slices.Sorted(maps.Keys(ask))

	// The call runs without the lock, so the stream keeps flowing meanwhile.
	res, err := s.repo.Snapshots(ctx, missing)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats.BackfillCalls++
	s.stats.BackfillSymbols += len(missing)
	if err != nil {
		// Not an attempt: Alpaca failing says nothing about the symbols (research R7).
		s.log.Warn("quote backfill failed", zap.Int("symbols", len(missing)), zap.Error(err))
		return
	}
	var marked []string
	for _, sym := range missing {
		snap, present := res[sym]
		if st := s.symbols[sym]; st != nil { // nil: unsubscribed during the call
			if present {
				s.applySnapshot(sym, st, snap)
			}
			st.prevCloseFetched = true
			if !st.hasPrice && !st.unavailable {
				if st.attempts++; st.attempts >= unavailableAfter && s.markUnavailable(sym) {
					marked = append(marked, sym)
				}
			}
		}
		if b := s.bars[sym]; b != nil && !b.confirmed && !b.unavailable {
			switch {
			case present:
				b.confirmed = true
			default:
				if b.attempts++; b.attempts >= unavailableAfter && s.markUnavailable(sym) {
					marked = append(marked, sym)
				}
			}
		}
	}
	if len(marked) > 0 {
		s.hub.Unavailable(marked)
	}
}

// applySnapshot applies the trade, then the quote (so the price is the last trade when there
// is one, FR-015), and the previous close. A new previous close alone is still published.
func (s *service) applySnapshot(sym string, st *priceState, snap Snapshot) {
	if !st.streamed && st.hasPrice {
		// A polled symbol is asked every run: a trade no newer than the price is not applied
		// again, and once a trade is the price, quotes are not applied (no live bid and ask).
		if snap.Trade != nil && st.basis == BasisTrade && !snap.Trade.Time.After(st.asOf) {
			snap.Trade = nil
		}
		if snap.Quote != nil && (st.basis == BasisTrade || !snap.Quote.Time.After(st.quoteAsOf)) {
			snap.Quote = nil
		}
	}
	newClose := snap.PreviousClose != nil && (st.previousClose == nil || *st.previousClose != *snap.PreviousClose)
	if snap.PreviousClose != nil {
		c := *snap.PreviousClose
		st.previousClose = &c
	}
	published := false
	if snap.Trade != nil {
		published = s.applyTrade(*snap.Trade)
	}
	if snap.Quote != nil {
		published = s.applyQuote(*snap.Quote) || published
	}
	if newClose && !published && st.hasPrice {
		s.hub.Publish(st.quote(sym))
	}
}

func (s *service) Reject(r Rejection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Reason == RejectLimit {
		switch r.Channel {
		case ChannelBars:
			s.rejectBarsLimit(r.Symbols)
		case ChannelQuotes:
			s.rejectQuotesLimit(r.Symbols)
		default:
			s.demote(r.Symbols)
		}
		return
	}
	var marked []string
	for _, sym := range r.Symbols {
		if s.markUnavailable(sym) {
			marked = append(marked, sym)
		}
	}
	if len(marked) > 0 {
		s.hub.Unavailable(marked)
	}
}

// markUnavailable marks sym unavailable on both channels (research R6) and reports whether it
// was available on either, so its subscribers are told once.
func (s *service) markUnavailable(sym string) bool {
	changed := false
	if p := s.symbols[sym]; p != nil && !p.unavailable {
		p.unavailable, changed = true, true
	}
	if b := s.bars[sym]; b != nil && !b.unavailable {
		b.unavailable, changed = true, true
	}
	return changed
}

// markAvailable is data arriving for sym: it exists, on both channels.
func (s *service) markAvailable(sym string) {
	if p := s.symbols[sym]; p != nil {
		p.unavailable = false
	}
	if b := s.bars[sym]; b != nil {
		b.unavailable, b.confirmed = false, true
	}
}

// demote moves price symbols the upstream refused for its limit to the poll; their clients
// keep them and are not told (owner decision 2026-12-20).
func (s *service) demote(symbols []string) {
	var gone []string
	for _, sym := range symbols {
		st := s.symbols[sym]
		if st == nil || !st.streamed {
			continue
		}
		st.streamed = false
		s.used -= cost(ChannelPrices)
		s.polled = append(s.polled, sym)
		gone = append(gone, sym)
	}
	if len(gone) > 0 {
		s.repo.Unwant(gone) // already dropped by the stream; keeps both sides in step
	}
}

// rejectQuotesLimit undoes quotes the upstream refused for its limit and tells each holder
// with the quotes channel; the symbols' prices are untouched.
func (s *service) rejectQuotesLimit(symbols []string) {
	perClient := map[uint64][]string{}
	var gone []string
	for _, sym := range symbols {
		if s.quotes[sym] == 0 {
			continue
		}
		delete(s.quotes, sym)
		s.used -= cost(ChannelQuotes)
		gone = append(gone, sym)
		for id, held := range s.quoteClients {
			if held[sym] {
				delete(held, sym)
				perClient[id] = append(perClient[id], sym)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(perClient)) {
		s.hub.SendChannelError(id, codeSymbolLimit, perClient[id], ChannelQuotes)
	}
	if len(gone) > 0 {
		s.repo.UnwantQuotes(gone)
	}
}

// rejectBarsLimit is rejectQuotesLimit for the bars group, which the hub also tracks.
func (s *service) rejectBarsLimit(symbols []string) {
	perClient := map[uint64][]string{}
	var gone []string
	for _, sym := range symbols {
		if s.bars[sym] == nil {
			continue
		}
		delete(s.bars, sym)
		s.used -= cost(ChannelBars)
		gone = append(gone, sym)
		for id, held := range s.barClients {
			if held[sym] {
				delete(held, sym)
				perClient[id] = append(perClient[id], sym)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(perClient)) {
		s.hub.UntrackBars(id, perClient[id])
		s.hub.SendChannelError(id, codeSymbolLimit, perClient[id], ChannelBars)
	}
	if len(gone) > 0 {
		s.repo.UnwantBars(gone)
	}
}

func (s *service) SetStatus(st Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st == s.status {
		return
	}
	s.status = st
	s.hub.Status(st)
}

func (s *service) TakeStats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.stats
	s.stats = Stats{}
	out.Polled = len(s.polled)
	out.UpstreamSymbols = len(s.symbols) - out.Polled
	out.QuotesSymbols = len(s.quotes)
	out.BarsSymbols = len(s.bars)
	out.Subscriptions = s.used
	for sym, st := range s.symbols {
		if st.unavailable {
			out.Unavailable++
		} else if b := s.bars[sym]; b != nil && b.unavailable {
			out.Unavailable++
		}
	}
	for sym, b := range s.bars {
		if b.unavailable && s.symbols[sym] == nil {
			out.Unavailable++
		}
	}
	return out
}

func (st *priceState) quote(symbol string) Quote {
	return Quote{
		Symbol:        symbol,
		Price:         st.price,
		Basis:         st.basis,
		Bid:           st.bid,
		Ask:           st.ask,
		PreviousClose: st.previousClose,
		AsOf:          st.asOf,
		Source:        st.source,
	}
}

// midpoint is FR-011: both sides → their mean; one side 0 → the other side; both 0 → none.
func midpoint(bid, ask float64) (float64, bool) {
	switch {
	case bid > 0 && ask > 0:
		return (bid + ask) / 2, true
	case bid > 0:
		return bid, true
	case ask > 0:
		return ask, true
	}
	return 0, false
}

// side turns Alpaca's "0 = no order" into nil.
func side(v float64) *float64 {
	if v <= 0 {
		return nil
	}
	return &v
}
