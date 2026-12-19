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

// StreamHandler receives what the stream reads. OnTrade and OnQuote are called from the read
// loop and must not block; all methods may be called from different goroutines.
type StreamHandler interface {
	OnTrade(symbol string, t Trade)
	OnQuote(symbol string, q Quote)
	OnState(s StreamState)
	// OnRejected reports symbols Alpaca refused. They are no longer wanted by the stream.
	OnRejected(symbols []string, reason RejectReason)
}

// Stream is one connection to Alpaca's market data WebSocket, subscribed to the trades and
// quotes of every wanted symbol.
type Stream interface {
	// Run connects once a symbol is wanted and keeps the connection up, reconnecting with
	// backoff, until ctx is cancelled. It returns ctx's error.
	Run(ctx context.Context, h StreamHandler) error
	// Subscribe and Unsubscribe change the wanted set and return at once; the change is sent
	// when connected, one request at a time.
	Subscribe(symbols []string)
	Unsubscribe(symbols []string)
}

var errAuthFailed = errors.New("alpaca stream: authentication failed")

type stream struct {
	cfg         Config
	log         *zap.Logger
	dial        func(ctx context.Context) (streamConn, error)
	backoffBase time.Duration

	mu     sync.Mutex
	wanted map[string]bool
	wake   chan struct{} // capacity 1: "the wanted set changed"
}

func NewStream(cfg Config, log *zap.Logger) Stream { return newStream(cfg, log) }

func newStream(cfg Config, log *zap.Logger) *stream {
	s := &stream{
		cfg:         cfg,
		log:         log,
		backoffBase: time.Second,
		wanted:      map[string]bool{},
		wake:        make(chan struct{}, 1),
	}
	s.dial = s.dialWebSocket
	return s
}

func (s *stream) Subscribe(symbols []string) {
	s.mu.Lock()
	for _, sym := range symbols {
		s.wanted[sym] = true
	}
	s.mu.Unlock()
	s.notify()
}

func (s *stream) Unsubscribe(symbols []string) {
	s.mu.Lock()
	for _, sym := range symbols {
		delete(s.wanted, sym)
	}
	s.mu.Unlock()
	s.notify()
}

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

// waitForWanted returns once at least one symbol is wanted (FR-001: no connection before).
func (s *stream) waitForWanted(ctx context.Context) error {
	for {
		s.mu.Lock()
		n := len(s.wanted)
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
	action  string
	symbols []string
}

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
	var wg sync.WaitGroup
	wg.Go(func() { readErr <- s.read(ctx, conn, h, replies) })
	defer func() {
		cancel()
		_ = conn.Close()
		wg.Wait()
	}()

	applied := map[string]bool{} // a new connection has no subscriptions
	var inflight *request
	live := false
	for {
		if inflight == nil {
			if inflight = s.nextRequest(applied); inflight != nil {
				if err := s.send(ctx, conn, StreamSubscribe{Action: inflight.action, Trades: inflight.symbols, Quotes: inflight.symbols}); err != nil {
					return true, err
				}
				s.log.Debug("alpaca stream subscription change",
					zap.String("action", inflight.action), zap.Int("symbols", len(inflight.symbols)))
			} else if !live {
				live = true
				setState(StreamConnected)
			}
		}

		select {
		case <-s.wake:
		case r := <-replies:
			if err := s.handleReply(r, inflight, applied, h); err != nil {
				return true, err
			}
			if inflight != nil {
				inflight = nil
				s.log.Debug("alpaca stream subscriptions", zap.Int("symbols", len(applied)))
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

// nextRequest is the next change to send: removals first, so a full account frees room
// before adding. nil when Alpaca already has the wanted set.
func (s *stream) nextRequest(applied map[string]bool) *request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var add, remove []string
	for sym := range applied {
		if !s.wanted[sym] {
			remove = append(remove, sym)
		}
	}
	for sym := range s.wanted {
		if !applied[sym] {
			add = append(add, sym)
		}
	}
	switch {
	case len(remove) > 0:
		slices.Sort(remove)
		return &request{action: "unsubscribe", symbols: remove}
	case len(add) > 0:
		slices.Sort(add)
		return &request{action: "subscribe", symbols: add}
	}
	return nil
}

// handleReply updates applied from Alpaca's answer to inflight and reports refused symbols.
// It returns an error for answers that end the connection.
func (s *stream) handleReply(r reply, inflight *request, applied map[string]bool, h StreamHandler) error {
	if r.sub != nil {
		clear(applied)
		for _, sym := range r.sub.Trades {
			applied[sym] = true
		}
		if inflight != nil && inflight.action == "subscribe" {
			var left []string
			for _, sym := range inflight.symbols {
				if !applied[sym] {
					left = append(left, sym)
				}
			}
			s.reject(h, left, RejectInvalid)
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
			s.reject(h, inflight.symbols, reason)
		} else {
			// Don't resend a refused unsubscribe forever: treat the symbols as gone.
			for _, sym := range inflight.symbols {
				delete(applied, sym)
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

func (s *stream) reject(h StreamHandler, symbols []string, reason RejectReason) {
	if len(symbols) == 0 {
		return
	}
	s.mu.Lock()
	for _, sym := range symbols {
		delete(s.wanted, sym)
	}
	s.mu.Unlock()
	s.log.Warn("alpaca stream refused symbols", zap.Int("symbols", len(symbols)), zap.Int("reason", int(reason)))
	h.OnRejected(slices.Clone(symbols), reason)
}

// read is the read loop. Trades and quotes go straight to the handler; subscription replies
// and errors go to the session. It never waits on anything but the socket and the session.
func (s *stream) read(ctx context.Context, conn streamConn, h StreamHandler, replies chan<- reply) error {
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
				continue // "success" after the handshake, bars, anything new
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
