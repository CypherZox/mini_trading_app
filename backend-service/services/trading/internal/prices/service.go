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

// maxUpstreamSymbols is Alpaca's 30 subscriptions ÷ 2 channels (trades and quotes), shared by
// every client (research R2).
const maxUpstreamSymbols = 15

// Service holds the price of every subscribed symbol and decides what clients receive.
// All methods are safe for concurrent use.
type Service interface {
	// Subscribe adds symbols for a client, sends it a snapshot of those with a price, and
	// returns the symbols refused because the upstream limit is reached.
	Subscribe(clientID uint64, symbols []string) (refused []string)
	Unsubscribe(clientID uint64, symbols []string)
	// Drop unsubscribes everything a client holds (it disconnected).
	Drop(clientID uint64)
	// Apply and ApplyQuote take a trade or quote from the stream or the backfill.
	Apply(t Trade)
	ApplyQuote(q QuoteTick)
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
	BackfillCalls   int
	BackfillSymbols int
	Unavailable     int // symbols unavailable now
	UpstreamSymbols int // symbols subscribed upstream now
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
}

type service struct {
	repo Repository
	hub  Hub
	log  *zap.Logger

	// mu guards everything below. Calls into the hub and repository made under it only touch
	// in-memory state (no I/O), so holding it keeps quotes published in order.
	mu      sync.Mutex
	symbols map[string]*priceState
	clients map[uint64]map[string]bool
	status  Status
	stats   Stats
}

func NewService(repo Repository, hub Hub, log *zap.Logger) Service {
	return &service{
		repo:    repo,
		hub:     hub,
		log:     log,
		symbols: map[string]*priceState{},
		clients: map[uint64]map[string]bool{},
		status:  StatusLive,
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
	var added, newUpstream, refused []string
	snapshot := []Quote{}
	for _, sym := range symbols {
		st := s.symbols[sym]
		if !held[sym] {
			if st == nil {
				if len(s.symbols) >= maxUpstreamSymbols {
					refused = append(refused, sym)
					continue
				}
				st = &priceState{}
				s.symbols[sym] = st
				newUpstream = append(newUpstream, sym)
			}
			st.refs++
			held[sym] = true
			added = append(added, sym)
		}
		if st.unavailable {
			// FR-018: a new subscription, from any client, starts polling again. Asking the
			// stream again covers a symbol it dropped after a rejection.
			st.unavailable, st.attempts = false, 0
			newUpstream = append(newUpstream, sym)
		}
		if st.hasPrice {
			snapshot = append(snapshot, st.quote(sym))
		}
	}
	if len(newUpstream) > 0 {
		s.repo.Want(newUpstream)
	}
	if len(added) > 0 {
		s.hub.Track(clientID, added)
	}
	s.hub.Snapshot(clientID, snapshot)
	return refused
}

func (s *service) Unsubscribe(clientID uint64, symbols []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsubscribe(clientID, symbols)
}

func (s *service) Drop(clientID uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsubscribe(clientID, slices.Sorted(maps.Keys(s.clients[clientID])))
	delete(s.clients, clientID)
}

// unsubscribe removes symbols the client holds; a symbol's last subscriber unwants it upstream.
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
				gone = append(gone, sym)
			}
		}
	}
	if len(removed) > 0 {
		s.hub.Untrack(clientID, removed)
	}
	if len(gone) > 0 {
		s.repo.Unwant(gone)
	}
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
	st.unavailable = false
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
		st.unavailable = false
	}
	if !st.hasPrice {
		return false
	}
	s.hub.Publish(st.quote(q.Symbol))
	return true
}

func (s *service) Backfill(ctx context.Context) {
	s.mu.Lock()
	var missing []string
	for sym, st := range s.symbols {
		if !st.unavailable && (!st.hasPrice || !st.prevCloseFetched) {
			missing = append(missing, sym)
		}
	}
	s.mu.Unlock()
	if len(missing) == 0 {
		return // SC-003: nothing to fill, no call
	}
	slices.Sort(missing)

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
		st := s.symbols[sym]
		if st == nil {
			continue // unsubscribed during the call
		}
		if snap, ok := res[sym]; ok {
			s.applySnapshot(sym, st, snap)
		}
		st.prevCloseFetched = true
		if !st.hasPrice && !st.unavailable {
			if st.attempts++; st.attempts >= unavailableAfter {
				st.unavailable = true
				marked = append(marked, sym)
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
		s.rejectLimit(r.Symbols)
		return
	}
	var marked []string
	for _, sym := range r.Symbols {
		if st := s.symbols[sym]; st != nil && !st.unavailable {
			st.unavailable = true
			marked = append(marked, sym)
		}
	}
	if len(marked) > 0 {
		s.hub.Unavailable(marked)
	}
}

// rejectLimit undoes subscriptions the upstream refused for its symbol limit, and tells each
// client that held them.
func (s *service) rejectLimit(symbols []string) {
	perClient := map[uint64][]string{}
	var gone []string
	for _, sym := range symbols {
		if s.symbols[sym] == nil {
			continue
		}
		delete(s.symbols, sym)
		gone = append(gone, sym)
		for id, held := range s.clients {
			if held[sym] {
				delete(held, sym)
				perClient[id] = append(perClient[id], sym)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(perClient)) {
		s.hub.Untrack(id, perClient[id])
		s.hub.SendError(id, codeSymbolLimit, perClient[id])
	}
	if len(gone) > 0 {
		s.repo.Unwant(gone) // already dropped by the stream; keeps both sides in step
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
	out.UpstreamSymbols = len(s.symbols)
	for _, st := range s.symbols {
		if st.unavailable {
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
