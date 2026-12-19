// Package alpacatest is the shared fake Alpaca for tests. No test talks to the real Alpaca.
//
// It does not import the alpaca package, so alpaca's own tests can use it: it speaks Alpaca's
// JSON directly.
package alpacatest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// waitTimeout bounds every wait on the fake, so a broken test fails instead of hanging.
const waitTimeout = 5 * time.Second

// Action is one message the fake received. Key and Secret are "[set]" or "[empty]", never the
// values.
type Action struct {
	Action      string
	Key         string
	Secret      string
	Trades      []string
	Quotes      []string
	Bars        []string
	UpdatedBars []string
	DailyBars   []string
}

// Stream is a fake of Alpaca's market data WebSocket. It sends "connected", answers "auth"
// and answers every subscribe or unsubscribe with the full subscription list, as Alpaca does.
type Stream struct {
	t   testing.TB
	srv *httptest.Server

	actions chan Action

	mu          sync.Mutex
	conns       int
	current     *websocket.Conn
	authErr     int             // answer auth with this error code instead of authenticated
	authErrN    int             // for this many more auths
	nextSubErr  int             // answer the next subscribe with this error code
	leaveOut    map[string]bool // symbols left out of subscribe replies
	limit       int             // max subscriptions over every channel; 0 means none
	trades      []string
	quotes      []string
	bars        []string
	updatedBars []string
	dailyBars   []string
	connChanged chan struct{}
}

func NewStream(t testing.TB) *Stream {
	t.Helper()
	s := &Stream{
		t:           t,
		actions:     make(chan Action, 64),
		leaveOut:    map[string]bool{},
		connChanged: make(chan struct{}, 16),
	}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	return s
}

// URL is the ws:// address to give the client as its stream URL.
func (s *Stream) URL() string { return "ws" + strings.TrimPrefix(s.srv.URL, "http") }

// FailAuth makes the next n auth messages get error code (402, 406…), then a closed
// connection.
func (s *Stream) FailAuth(code, n int) { s.mu.Lock(); s.authErr, s.authErrN = code, n; s.mu.Unlock() }

// FailNextSubscribe answers the next subscribe with error code (400, 405…).
func (s *Stream) FailNextSubscribe(code int) { s.mu.Lock(); s.nextSubErr = code; s.mu.Unlock() }

// LeaveOut makes subscribe replies omit symbols, as if Alpaca refused them silently.
func (s *Stream) LeaveOut(symbols ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sym := range symbols {
		s.leaveOut[sym] = true
	}
}

// SetLimit refuses with 405 any subscribe that would take the subscriptions past n, counted
// per symbol per channel over trades, quotes, bars, updatedBars and dailyBars.
func (s *Stream) SetLimit(n int) { s.mu.Lock(); s.limit = n; s.mu.Unlock() }

// Connections is how many connections the fake has accepted so far.
func (s *Stream) Connections() int { s.mu.Lock(); defer s.mu.Unlock(); return s.conns }

// Subscribed returns the current trades list, sorted.
func (s *Stream) Subscribed() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.trades)
}

// SubscribedBars returns the current bars list, sorted.
func (s *Stream) SubscribedBars() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.bars)
}

// SubscribedAll returns the current updatedBars and dailyBars lists, sorted.
func (s *Stream) SubscribedAll() (updatedBars, dailyBars []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.updatedBars), slices.Clone(s.dailyBars)
}

// Next waits for the next action the fake receives.
func (s *Stream) Next(t testing.TB) Action {
	t.Helper()
	select {
	case a := <-s.actions:
		return a
	case <-time.After(waitTimeout):
		t.Fatalf("alpacatest: no action received within %s", waitTimeout)
		return Action{}
	}
}

// NoAction fails the test if an action is already waiting.
func (s *Stream) NoAction(t testing.TB) {
	t.Helper()
	select {
	case a := <-s.actions:
		t.Fatalf("alpacatest: unexpected action %+v", a)
	default:
	}
}

// WaitConnections waits until the fake has accepted n connections.
func (s *Stream) WaitConnections(t testing.TB, n int) {
	t.Helper()
	deadline := time.After(waitTimeout)
	for s.Connections() < n {
		select {
		case <-s.connChanged:
		case <-deadline:
			t.Fatalf("alpacatest: %d connections, want %d", s.Connections(), n)
		}
	}
}

// Send pushes one raw frame (a JSON array) to the current connection.
func (s *Stream) Send(t testing.TB, frame string) {
	t.Helper()
	s.mu.Lock()
	c := s.current
	s.mu.Unlock()
	if c == nil {
		t.Fatal("alpacatest: no connection to send to")
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatalf("alpacatest: send: %v", err)
	}
}

// Drop closes the current connection without a close handshake, like a network failure.
func (s *Stream) Drop() {
	s.mu.Lock()
	c := s.current
	s.mu.Unlock()
	if c != nil {
		_ = c.CloseNow()
	}
}

func (s *Stream) serve(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()

	s.mu.Lock()
	s.conns++
	s.current = c
	// A new connection starts with no subscriptions, as on Alpaca.
	s.trades, s.quotes, s.bars, s.updatedBars, s.dailyBars = nil, nil, nil, nil, nil
	s.mu.Unlock()
	select {
	case s.connChanged <- struct{}{}:
	default:
	}

	ctx := r.Context()
	if s.write(ctx, c, `[{"T":"success","msg":"connected"}]`) != nil {
		return
	}
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		var msg struct {
			Action      string   `json:"action"`
			Key         string   `json:"key"`
			Secret      string   `json:"secret"`
			Trades      []string `json:"trades"`
			Quotes      []string `json:"quotes"`
			Bars        []string `json:"bars"`
			UpdatedBars []string `json:"updatedBars"`
			DailyBars   []string `json:"dailyBars"`
		}
		if err := json.Unmarshal(data, &msg); err != nil {
			_ = s.write(ctx, c, `[{"T":"error","code":400,"msg":"invalid syntax"}]`)
			continue
		}
		// Decide the answer before recording the action, so a test reacting to the action
		// can't change it.
		code := 0
		if msg.Action == "auth" {
			s.mu.Lock()
			if s.authErrN > 0 {
				s.authErrN--
				code = s.authErr
			}
			s.mu.Unlock()
		}
		s.actions <- Action{Action: msg.Action, Key: mask(msg.Key), Secret: mask(msg.Secret), Trades: msg.Trades, Quotes: msg.Quotes,
			Bars: msg.Bars, UpdatedBars: msg.UpdatedBars, DailyBars: msg.DailyBars}

		switch msg.Action {
		case "auth":
			if code != 0 {
				_ = s.write(ctx, c, fmt.Sprintf(`[{"T":"error","code":%d,"msg":"refused"}]`, code))
				return
			}
			if s.write(ctx, c, `[{"T":"success","msg":"authenticated"}]`) != nil {
				return
			}
		case "subscribe", "unsubscribe":
			if s.write(ctx, c, s.apply(msg.Action, [5][]string{msg.Trades, msg.Quotes, msg.Bars, msg.UpdatedBars, msg.DailyBars})) != nil {
				return
			}
		}
	}
}

// apply changes the subscription lists (trades, quotes, bars, updatedBars, dailyBars, in
// that order) and returns the reply frame.
func (s *Stream) apply(action string, req [5][]string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if action == "subscribe" && s.nextSubErr != 0 {
		code := s.nextSubErr
		s.nextSubErr = 0
		return fmt.Sprintf(`[{"T":"error","code":%d,"msg":"refused"}]`, code)
	}
	lists := [5]*[]string{&s.trades, &s.quotes, &s.bars, &s.updatedBars, &s.dailyBars}
	var next [5][]string
	total := 0
	for i, l := range lists {
		if action == "subscribe" {
			next[i] = s.add(*l, req[i])
		} else {
			next[i] = slices.DeleteFunc(slices.Clone(*l), func(x string) bool { return slices.Contains(req[i], x) })
		}
		total += len(next[i])
	}
	if action == "subscribe" && s.limit > 0 && total > s.limit {
		return `[{"T":"error","code":405,"msg":"symbol limit exceeded"}]`
	}
	for i, l := range lists {
		*l = next[i]
	}
	reply, _ := json.Marshal([]any{map[string]any{
		"T": "subscription", "trades": nonNil(s.trades), "quotes": nonNil(s.quotes), "bars": nonNil(s.bars),
		"updatedBars": nonNil(s.updatedBars), "dailyBars": nonNil(s.dailyBars),
	}})
	return string(reply)
}

func (s *Stream) add(list, symbols []string) []string {
	out := slices.Clone(list)
	for _, sym := range symbols {
		if !s.leaveOut[sym] && !slices.Contains(out, sym) {
			out = append(out, sym)
		}
	}
	slices.Sort(out)
	return out
}

func (s *Stream) write(ctx context.Context, c *websocket.Conn, frame string) error {
	ctx, cancel := context.WithTimeout(ctx, waitTimeout)
	defer cancel()
	return c.Write(ctx, websocket.MessageText, []byte(frame))
}

func mask(v string) string {
	if v == "" {
		return "[empty]"
	}
	return "[set]"
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
