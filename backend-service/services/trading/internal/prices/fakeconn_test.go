package prices_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
)

var errConnClosed = errors.New("connection closed")

// fakeConn is a client socket made of channels, so it works with fake time (research R10).
// The test plays the app: it sends through in and reads what the server wrote from out.
type fakeConn struct {
	in     chan []byte
	out    chan written
	block  atomic.Bool // writes wait until their context ends, like a client that stopped reading
	closed chan struct{}
	once   sync.Once

	mu     sync.Mutex
	code   websocket.StatusCode
	reason string
}

type written struct {
	at   time.Time
	data []byte
}

func newFakeConn() *fakeConn {
	return &fakeConn{in: make(chan []byte, 16), out: make(chan written, 256), closed: make(chan struct{})}
}

func (c *fakeConn) Read(ctx context.Context) ([]byte, error) {
	select {
	case b := <-c.in:
		return b, nil
	case <-c.closed:
		return nil, errConnClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *fakeConn) Write(ctx context.Context, data []byte) error {
	if c.block.Load() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.closed:
			return errConnClosed
		}
	}
	select {
	case c.out <- written{at: time.Now(), data: data}:
		return nil
	case <-c.closed:
		return errConnClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *fakeConn) Close(code websocket.StatusCode, reason string) error {
	c.once.Do(func() {
		c.mu.Lock()
		c.code, c.reason = code, reason
		c.mu.Unlock()
		close(c.closed)
	})
	return nil
}

// send is the app sending a message.
func (c *fakeConn) send(msg string) { c.in <- []byte(msg) }

// msg is one decoded server message, with when it was written.
type msg struct {
	at time.Time
	m  map[string]any
}

func (m msg) typ() string { s, _ := m.m["type"].(string); return s }

// received returns what the server wrote since the last call, once everything has settled.
func (c *fakeConn) received(t *testing.T) []msg {
	t.Helper()
	synctest.Wait()
	var out []msg
	for {
		select {
		case w := <-c.out:
			var m map[string]any
			if err := json.Unmarshal(w.data, &m); err != nil {
				t.Fatalf("server wrote invalid JSON %q: %v", w.data, err)
			}
			out = append(out, msg{at: w.at, m: m})
		default:
			return out
		}
	}
}

// closedWith reports the close code and reason, and whether the server closed the socket.
func (c *fakeConn) closedWith() (websocket.StatusCode, string, bool) {
	select {
	case <-c.closed:
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.code, c.reason, true
	default:
		return 0, "", false
	}
}

func types(msgs []msg) []string {
	out := make([]string, len(msgs))
	for i, m := range msgs {
		out[i] = m.typ()
	}
	return out
}

// quoteSymbols lists the symbols of a quotes or snapshot message, in order.
func quoteSymbols(m msg) []string {
	data, _ := m.m["data"].([]any)
	out := make([]string, len(data))
	for i, q := range data {
		out[i], _ = q.(map[string]any)["symbol"].(string)
	}
	return out
}

func quoteField(m msg, i int, field string) any {
	return m.m["data"].([]any)[i].(map[string]any)[field]
}
