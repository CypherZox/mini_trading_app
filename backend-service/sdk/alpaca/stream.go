package alpaca

//go:generate go tool mockgen -source=stream.go -destination=mocks/stream.go -package=mocks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"
)

const (
	authWait   = 10 * time.Second // Alpaca's own auth timeout
	writeWait  = 5 * time.Second
	maxBackoff = 60 * time.Second
)

// StreamState is the upstream connection's state as the rest of the app needs it.
type StreamState int

const (
	// StreamConnected: authenticated, and every wanted symbol's subscription is confirmed.
	StreamConnected StreamState = iota + 1
	// StreamReconnecting: the connection dropped or was refused; the stream is retrying.
	StreamReconnecting
	// StreamAuthFailed: Alpaca refused the keys (402). The stream stops until restart.
	StreamAuthFailed
)

func (s StreamState) String() string {
	switch s {
	case StreamConnected:
		return "connected"
	case StreamReconnecting:
		return "reconnecting"
	case StreamAuthFailed:
		return "auth_failed"
	}
	return fmt.Sprintf("StreamState(%d)", int(s))
}

// RejectReason says why Alpaca refused a subscribe request's symbols.
type RejectReason int

const (
	// RejectInvalid: left out of the reply, or the request got error 400.
	RejectInvalid RejectReason = iota + 1
	// RejectLimit: error 405, the account's symbol limit.
	RejectLimit
)

// BarKind says which bar channel an element came from.
type BarKind int

const (
	// BarMinute is a "b" element: a minute's bar, sent right after the minute ends.
	BarMinute BarKind = iota + 1
	// BarUpdated is a "u" element: a minute's bar sent again after late trades.
	BarUpdated
	// BarDaily is a "d" element: the day's bar so far.
	BarDaily
)

// StreamHandler receives what the stream reads. OnTrade and OnQuote are called from the read
// loop and must not block; all methods may be called from different goroutines.
type StreamHandler interface {
	OnTrade(symbol string, t Trade)
	OnQuote(symbol string, q Quote)
	OnState(s StreamState)
	// OnRejected reports symbols whose trades Alpaca refused. They are no longer wanted.
	OnRejected(symbols []string, reason RejectReason)
	// OnQuotesRejected is OnRejected for the quotes group.
	OnQuotesRejected(symbols []string, reason RejectReason)
}

// BarHandler is optionally implemented by a StreamHandler that wants bars. A handler without
// it never sees bars. OnBar is called from the read loop and must not block.
type BarHandler interface {
	OnBar(symbol string, kind BarKind, b Bar)
	// OnBarsRejected reports symbols whose bars Alpaca refused. They are no longer wanted on
	// the bars group; their trades and quotes are not affected.
	OnBarsRejected(symbols []string, reason RejectReason)
}

// Stream is one connection to Alpaca's market data WebSocket. It keeps three channel groups,
// each with its own wanted set: trades, quotes, and bars (bars, updatedBars and dailyBars).
type Stream interface {
	// Run connects once a symbol is wanted and keeps the connection up, reconnecting with
	// backoff, until ctx is cancelled. It returns ctx's error.
	Run(ctx context.Context, h StreamHandler) error
	// Subscribe and Unsubscribe change the trades group's wanted set and return at once; the
	// change is sent when connected, one request at a time.
	Subscribe(symbols []string)
	Unsubscribe(symbols []string)
	// SubscribeQuotes and UnsubscribeQuotes do the same for the quotes group.
	SubscribeQuotes(symbols []string)
	UnsubscribeQuotes(symbols []string)
	// SubscribeBars and UnsubscribeBars do the same for the bars group.
	SubscribeBars(symbols []string)
	UnsubscribeBars(symbols []string)
}

// group is one of the stream's channel groups.
type group int

const (
	groupTrades group = iota
	groupQuotes
	groupBars
)

// numGroups is how many groups there are; requests go in group order.
const numGroups = 3

func (g group) String() string {
	switch g {
	case groupQuotes:
		return "quotes"
	case groupBars:
		return "bars"
	}
	return "trades"
}

var errAuthFailed = errors.New("alpaca stream: authentication failed")

type stream struct {
	cfg         Config
	log         *zap.Logger
	dial        func(ctx context.Context) (streamConn, error)
	backoffBase time.Duration

	mu     sync.Mutex
	wanted [numGroups]map[string]bool // per group
	wake   chan struct{}              // capacity 1: "a wanted set changed"
}

func NewStream(cfg Config, log *zap.Logger) Stream { return newStream(cfg, log) }

func newStream(cfg Config, log *zap.Logger) *stream {
	s := &stream{
		cfg:         cfg,
		log:         log,
		backoffBase: time.Second,
		wanted:      [numGroups]map[string]bool{{}, {}, {}},
		wake:        make(chan struct{}, 1),
	}
	s.dial = s.dialWebSocket
	return s
}

func (s *stream) Subscribe(symbols []string)         { s.change(groupTrades, symbols, true) }
func (s *stream) Unsubscribe(symbols []string)       { s.change(groupTrades, symbols, false) }
func (s *stream) SubscribeQuotes(symbols []string)   { s.change(groupQuotes, symbols, true) }
func (s *stream) UnsubscribeQuotes(symbols []string) { s.change(groupQuotes, symbols, false) }
func (s *stream) SubscribeBars(symbols []string)     { s.change(groupBars, symbols, true) }
func (s *stream) UnsubscribeBars(symbols []string)   { s.change(groupBars, symbols, false) }

func (s *stream) change(g group, symbols []string, want bool) {
	s.mu.Lock()
	set := s.wantedSet(g)
	for _, sym := range symbols {
		if want {
			set[sym] = true
		} else {
			delete(set, sym)
		}
	}
	s.mu.Unlock()
	s.notify()
}

// wantedSet is g's wanted set; the caller holds mu.
func (s *stream) wantedSet(g group) map[string]bool { return s.wanted[g] }

func (s *stream) notify() {
	select {
	case s.wake <- struct{}{}:
	default: // a wake-up is already pending; it covers this change too
	}
}

func (s *stream) Run(ctx context.Context, h StreamHandler) error {
	var last StreamState
	setState := func(st StreamState) {
		if st != last {
			last = st
			h.OnState(st)
		}
	}
	attempt := 0
	for {
		if err := s.waitForWanted(ctx); err != nil {
			return err
		}
		conn, err := s.dial(ctx)
		if err == nil {
			s.log.Info("alpaca stream connected")
			var authenticated bool
			authenticated, err = s.session(ctx, conn, h, setState)
			_ = conn.Close()
			if authenticated {
				attempt = 0
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, errAuthFailed) {
			s.log.Error("alpaca stream authentication failed; not reconnecting until restart")
			setState(StreamAuthFailed)
			<-ctx.Done()
			return ctx.Err()
		}

		setState(StreamReconnecting)
		delay := s.backoff(attempt)
		attempt++
		s.log.Warn("alpaca stream disconnected", zap.Error(err),
			zap.Int("attempt", attempt), zap.Duration("retry_in", delay))
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// backoff is full jitter: a random delay below a cap that doubles from backoffBase per
// attempt, up to maxBackoff.
func (s *stream) backoff(attempt int) time.Duration {
	limit := maxBackoff
	if attempt < 16 { // beyond that the shift is past the cap anyway
		limit = min(maxBackoff, s.backoffBase<<attempt)
	}
	return rand.N(limit)
}

// waitForWanted returns once at least one symbol is wanted on either group (FR-001: no
// connection before).
func (s *stream) waitForWanted(ctx context.Context) error {
	for {
		s.mu.Lock()
		n := 0
		for _, w := range s.wanted {
			n += len(w)
		}
		s.mu.Unlock()
		if n > 0 {
			return nil
		}
		select {
		case <-s.wake:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// reply is a subscription list or an error element, passed from the reader to the session.
type reply struct {
	sub  *StreamSubscription
	ctrl *StreamControl
}

// request is the one subscribe or unsubscribe waiting for Alpaca's answer.
type request struct {
	group   group
	action  string
	symbols []string
}

// message is the request as Alpaca expects it: one channel for trades or quotes, the three
// bar channels for bars.
func (r *request) message() StreamSubscribe {
	m := StreamSubscribe{Action: r.action}
	switch r.group {
	case groupTrades:
		m.Trades = r.symbols
	case groupQuotes:
		m.Quotes = r.symbols
	case groupBars:
		m.Bars, m.UpdatedBars, m.DailyBars = r.symbols, r.symbols, r.symbols
	}
	return m
}

// applied is what Alpaca has confirmed on this connection, per group.
type applied [numGroups]map[string]bool

// session authenticates on conn, then keeps Alpaca's subscriptions equal to the wanted set
// until the connection fails. authenticated reports whether the handshake succeeded.
func (s *stream) session(ctx context.Context, conn streamConn, h StreamHandler, setState func(StreamState)) (authenticated bool, err error) {
	if err := s.handshake(ctx, conn); err != nil {
		return false, err
	}
	s.log.Info("alpaca stream authenticated")

	ctx, cancel := context.WithCancel(ctx)
	replies := make(chan reply, 16)
	readErr := make(chan error, 1)
	bh, _ := h.(BarHandler)
	var wg sync.WaitGroup
	wg.Go(func() { readErr <- s.read(ctx, conn, h, bh, replies) })
	defer func() {
		cancel()
		_ = conn.Close()
		wg.Wait()
	}()

	ap := applied{{}, {}, {}} // a new connection has no subscriptions
	var inflight *request
	live := false
	for {
		if inflight == nil {
			if inflight = s.nextRequest(ap); inflight != nil {
				if err := s.send(ctx, conn, inflight.message()); err != nil {
					return true, err
				}
				s.log.Debug("alpaca stream subscription change", zap.Stringer("group", inflight.group),
					zap.String("action", inflight.action), zap.Int("symbols", len(inflight.symbols)))
			} else if !live {
				live = true
				setState(StreamConnected)
			}
		}

		select {
		case <-s.wake:
		case r := <-replies:
			if err := s.handleReply(r, inflight, ap, h, bh); err != nil {
				return true, err
			}
			if inflight != nil {
				inflight = nil
				s.log.Debug("alpaca stream subscriptions", zap.Int("symbols", len(ap[groupTrades])),
					zap.Int("quotes_symbols", len(ap[groupQuotes])), zap.Int("bars_symbols", len(ap[groupBars])))
			}
		case err := <-readErr:
			return true, err
		}
	}
}

// handshake waits for "connected", sends the keys and waits for "authenticated".
func (s *stream) handshake(ctx context.Context, conn streamConn) error {
	ctx, cancel := context.WithTimeout(ctx, authWait)
	defer cancel()
	if err := s.expect(ctx, conn, "connected"); err != nil {
		return err
	}
	if err := s.send(ctx, conn, StreamAuth{Action: "auth", Key: s.cfg.APIKey, Secret: s.cfg.SecretKey}); err != nil {
		return err
	}
	return s.expect(ctx, conn, "authenticated")
}

// expect reads frames until a "success" element with msg, or fails on an "error" element.
func (s *stream) expect(ctx context.Context, conn streamConn, msg string) error {
	for {
		data, err := conn.Read(ctx)
		if err != nil {
			return fmt.Errorf("alpaca stream: waiting for %s: %w", msg, err)
		}
		var elems []StreamControl
		if err := json.Unmarshal(data, &elems); err != nil {
			return fmt.Errorf("alpaca stream: waiting for %s: %w", msg, err)
		}
		for _, e := range elems {
			switch {
			case e.T == "success" && e.Msg == msg:
				return nil
			case e.T == "error" && e.Code == 402:
				return errAuthFailed
			case e.T == "error":
				return fmt.Errorf("alpaca stream: error %d while waiting for %s", e.Code, msg)
			}
		}
	}
}

// nextRequest is the next change to send: removals for trades, quotes and bars, then
// additions in the same order, so a full account frees room before adding. nil when Alpaca
// already has every wanted set.
func (s *stream) nextRequest(ap applied) *request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var add, remove [numGroups][]string
	for g := range group(numGroups) {
		wanted := s.wantedSet(g)
		for sym := range ap[g] {
			if !wanted[sym] {
				remove[g] = append(remove[g], sym)
			}
		}
		for sym := range wanted {
			if !ap[g][sym] {
				add[g] = append(add[g], sym)
			}
		}
	}
	for _, step := range []struct {
		action string
		lists  [numGroups][]string
	}{{"unsubscribe", remove}, {"subscribe", add}} {
		for g := range group(numGroups) {
			if syms := step.lists[g]; len(syms) > 0 {
				slices.Sort(syms)
				return &request{group: g, action: step.action, symbols: syms}
			}
		}
	}
	return nil
}

// handleReply updates ap from Alpaca's answer to inflight and reports refused symbols. It
// returns an error for answers that end the connection.
func (s *stream) handleReply(r reply, inflight *request, ap applied, h StreamHandler, bh BarHandler) error {
	if r.sub != nil {
		for g, list := range [numGroups][]string{r.sub.Trades, r.sub.Quotes, r.sub.Bars} {
			clear(ap[g])
			for _, sym := range list {
				ap[g][sym] = true
			}
		}
		if inflight != nil && inflight.action == "subscribe" {
			var left []string
			for _, sym := range inflight.symbols {
				if !ap[inflight.group][sym] {
					left = append(left, sym)
				}
			}
			s.reject(h, bh, inflight.group, left, RejectInvalid)
		}
		return nil
	}

	switch code := r.ctrl.Code; {
	case code == 402:
		return errAuthFailed
	case (code == 400 || code == 405) && inflight != nil:
		if inflight.action == "subscribe" {
			reason := RejectInvalid
			if code == 405 {
				reason = RejectLimit
			}
			s.reject(h, bh, inflight.group, inflight.symbols, reason)
		} else {
			// Don't resend a refused unsubscribe forever: treat the symbols as gone.
			for _, sym := range inflight.symbols {
				delete(ap[inflight.group], sym)
			}
		}
		return nil
	case code == 400 || code == 405:
		s.log.Warn("alpaca stream error without a pending request", zap.Int("code", code))
		return nil
	default:
		return fmt.Errorf("alpaca stream: error %d", code)
	}
}

// reject drops symbols from g's wanted set and tells the handler that owns g.
func (s *stream) reject(h StreamHandler, bh BarHandler, g group, symbols []string, reason RejectReason) {
	if len(symbols) == 0 {
		return
	}
	s.mu.Lock()
	set := s.wantedSet(g)
	for _, sym := range symbols {
		delete(set, sym)
	}
	s.mu.Unlock()
	s.log.Warn("alpaca stream refused symbols", zap.Stringer("group", g),
		zap.Int("symbols", len(symbols)), zap.Int("reason", int(reason)))
	switch {
	case g == groupTrades:
		h.OnRejected(slices.Clone(symbols), reason)
	case g == groupQuotes:
		h.OnQuotesRejected(slices.Clone(symbols), reason)
	case bh != nil:
		bh.OnBarsRejected(slices.Clone(symbols), reason)
	}
}

// read is the read loop. Trades, quotes and (for a BarHandler) bars go straight to the
// handler; subscription replies and errors go to the session. It never waits on anything but
// the socket and the session.
func (s *stream) read(ctx context.Context, conn streamConn, h StreamHandler, bh BarHandler, replies chan<- reply) error {
	for {
		data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		var elems []json.RawMessage
		if err := json.Unmarshal(data, &elems); err != nil {
			return fmt.Errorf("alpaca stream: decode frame: %w", err)
		}
		for _, raw := range elems {
			// encoding/json matches keys case-insensitively when no field matches exactly, so
			// without the "t" field the timestamp key "t" would overwrite T.
			var env struct {
				T    string          `json:"T"`
				Time json.RawMessage `json:"t"`
			}
			if json.Unmarshal(raw, &env) != nil {
				continue
			}
			var r reply
			switch env.T {
			case "t":
				var m StreamTrade
				if json.Unmarshal(raw, &m) == nil {
					h.OnTrade(m.Symbol, m.Trade)
				}
				continue
			case "q":
				var m StreamQuote
				if json.Unmarshal(raw, &m) == nil {
					h.OnQuote(m.Symbol, m.Quote)
				}
				continue
			case "b", "u", "d":
				if bh == nil {
					continue
				}
				var m StreamBar
				if json.Unmarshal(raw, &m) == nil {
					bh.OnBar(m.Symbol, barKind(env.T), m.Bar)
				}
				continue
			case "subscription":
				r.sub = &StreamSubscription{}
				if json.Unmarshal(raw, r.sub) != nil {
					continue
				}
			case "error":
				r.ctrl = &StreamControl{}
				if json.Unmarshal(raw, r.ctrl) != nil {
					continue
				}
			default:
				continue // "success" after the handshake, anything new
			}
			select {
			case replies <- r:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

func (s *stream) send(ctx context.Context, conn streamConn, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("alpaca stream: encode: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	if err := conn.Write(ctx, data); err != nil {
		return fmt.Errorf("alpaca stream: write: %w", err)
	}
	return nil
}

// barKind maps a bar element's T to its kind.
func barKind(t string) BarKind {
	switch t {
	case "u":
		return BarUpdated
	case "d":
		return BarDaily
	}
	return BarMinute
}
