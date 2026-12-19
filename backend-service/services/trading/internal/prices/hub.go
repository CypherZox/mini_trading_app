package prices

//go:generate go tool mockgen -source=hub.go -destination=mocks/hub_mock.go -package=mocks

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
	"go.uber.org/zap"
)

const (
	batchInterval = 100 * time.Millisecond // FR-023
	controlQueue  = 16                     // research R8
	writeTimeout  = 5 * time.Second
)

// ClientConn is what the hub and handler need from a client's WebSocket. Tests use a
// channel-backed fake, because a real socket can't be used with fake time.
type ClientConn interface {
	Read(ctx context.Context) ([]byte, error)
	Write(ctx context.Context, data []byte) error
	Close(code websocket.StatusCode, reason string) error
}

// Hub delivers messages to client sockets. Nothing else writes to a socket.
type Hub interface {
	// Publish makes q the latest quote for every client tracking q.Symbol.
	Publish(q Quote)
	// Unavailable tells each tracking client which of symbols will get no price.
	Unavailable(symbols []string)
	// Status tells every ready client the upstream state, and remembers it for new ones.
	Status(s Status)
	// Snapshot sends a client the prices it just subscribed to.
	Snapshot(clientID uint64, quotes []Quote)
	// SendError sends a client an error that leaves the socket open.
	SendError(clientID uint64, code string, symbols []string)
	// Track and Untrack change which symbols' quotes a client receives.
	Track(clientID uint64, symbols []string)
	Untrack(clientID uint64, symbols []string)

	// Register starts delivering to conn and returns the client's ID. requestID is for logs.
	Register(conn ClientConn, requestID string) uint64
	// Ready sends "ready", then the upstream status when it isn't live.
	Ready(clientID uint64)
	// CloseWithError sends an error with code, then closes the socket with 1008 and code as
	// the reason.
	CloseWithError(clientID uint64, code string)
	// Remove stops delivering to a client, closes its socket if still open, and returns once
	// its writer has finished.
	Remove(clientID uint64)
	// CloseAll closes every socket with 1001 and returns once every writer has finished.
	CloseAll()
	// Count is the number of connected clients.
	Count() int
}

// controlItem is one message waiting in a client's control queue, or the instruction to close.
type controlItem struct {
	data     []byte
	snapshot []Quote // marshalled when written, so sentAt is the write time
	isSnap   bool
	close    bool
	code     websocket.StatusCode
	reason   string
}

type client struct {
	id        uint64
	requestID string
	conn      ClientConn
	ctx       context.Context // ends on shutdown or when the client is too slow
	cancel    context.CancelFunc
	signal    chan struct{} // capacity 1: control is waiting
	done      chan struct{} // closed when the writer has exited

	// mu guards the fields below. Publishers hold it only to change memory.
	mu      sync.Mutex
	ready   bool
	pending map[string]Quote
	control []controlItem
	closing bool // a close is queued, or the writer has stopped: drop new messages
	slow    bool
	symbols map[string]bool
}

type hub struct {
	log    *zap.Logger
	ctx    context.Context // ends at CloseAll
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.RWMutex
	nextID  uint64
	clients map[uint64]*client
	index   map[string]map[uint64]*client // symbol → clients tracking it
	status  Status
}

func NewHub(log *zap.Logger) Hub {
	ctx, cancel := context.WithCancel(context.Background())
	return &hub{
		log:     log,
		ctx:     ctx,
		cancel:  cancel,
		clients: map[uint64]*client{},
		index:   map[string]map[uint64]*client{},
		status:  StatusLive,
	}
}

func (h *hub) Register(conn ClientConn, requestID string) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextID++
	ctx, cancel := context.WithCancel(h.ctx)
	c := &client{
		id: h.nextID, requestID: requestID, conn: conn, ctx: ctx, cancel: cancel,
		signal: make(chan struct{}, 1), done: make(chan struct{}),
		pending: map[string]Quote{}, symbols: map[string]bool{},
	}
	h.clients[c.id] = c
	if h.ctx.Err() != nil { // shutting down: refuse politely
		c.closing = true
		_ = conn.Close(websocket.StatusGoingAway, "")
		close(c.done)
		return c.id
	}
	h.wg.Go(func() { h.write(c) })
	return c.id
}

func (h *hub) Ready(clientID uint64) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	c := h.clients[clientID]
	if c == nil {
		return
	}
	c.mu.Lock()
	c.ready = true
	c.mu.Unlock()
	h.enqueue(c, controlItem{data: marshal(typeMessage{Type: "ready"})})
	if h.status != StatusLive {
		h.enqueue(c, controlItem{data: marshal(statusMessage{Type: "status", Upstream: h.status})})
	}
}

func (h *hub) Publish(q Quote) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range h.index[q.Symbol] {
		c.mu.Lock()
		if !c.closing {
			c.pending[q.Symbol] = q // latest only: an unsent older quote is replaced
		}
		c.mu.Unlock()
	}
}

func (h *hub) Unavailable(symbols []string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	perClient := map[*client][]string{}
	for _, sym := range symbols {
		for _, c := range h.index[sym] {
			perClient[c] = append(perClient[c], sym)
		}
	}
	for c, syms := range perClient {
		h.enqueue(c, controlItem{data: marshal(symbolsMessage{Type: "unavailable", Symbols: syms})})
	}
}

func (h *hub) Status(st Status) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.status = st
	data := marshal(statusMessage{Type: "status", Upstream: st})
	for _, c := range h.clients {
		c.mu.Lock()
		ready := c.ready
		c.mu.Unlock()
		if ready {
			h.enqueue(c, controlItem{data: data})
		}
	}
}

func (h *hub) Snapshot(clientID uint64, quotes []Quote) {
	if c := h.client(clientID); c != nil {
		h.enqueue(c, controlItem{snapshot: quotes, isSnap: true})
	}
}

func (h *hub) SendError(clientID uint64, code string, symbols []string) {
	if c := h.client(clientID); c != nil {
		h.enqueue(c, controlItem{data: errorData(code, symbols)})
	}
}

func (h *hub) CloseWithError(clientID uint64, code string) {
	if c := h.client(clientID); c != nil {
		h.enqueue(c, controlItem{data: errorData(code, nil)})
		h.enqueueClose(c, websocket.StatusPolicyViolation, code)
	}
}

func (h *hub) Track(clientID uint64, symbols []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.clients[clientID]
	if c == nil {
		return
	}
	for _, sym := range symbols {
		if h.index[sym] == nil {
			h.index[sym] = map[uint64]*client{}
		}
		h.index[sym][c.id] = c
		c.symbols[sym] = true
	}
}

func (h *hub) Untrack(clientID uint64, symbols []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.clients[clientID]; c != nil {
		h.untrack(c, symbols)
	}
}

func (h *hub) untrack(c *client, symbols []string) {
	for _, sym := range symbols {
		delete(h.index[sym], c.id)
		if len(h.index[sym]) == 0 {
			delete(h.index, sym)
		}
		delete(c.symbols, sym)
		c.mu.Lock()
		delete(c.pending, sym)
		c.mu.Unlock()
	}
}

func (h *hub) Remove(clientID uint64) {
	h.mu.Lock()
	c := h.clients[clientID]
	if c != nil {
		h.untrack(c, slices.Collect(maps.Keys(c.symbols)))
		delete(h.clients, clientID)
	}
	h.mu.Unlock()
	if c == nil {
		return
	}
	h.enqueueClose(c, websocket.StatusNormalClosure, "")
	<-c.done
}

func (h *hub) CloseAll() {
	h.cancel()
	h.wg.Wait()
}

func (h *hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *hub) client(id uint64) *client {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.clients[id]
}

// enqueue adds a control message. A client whose queue is full is too slow: its pending write
// is cancelled and its writer closes it. Nothing here touches the socket.
func (h *hub) enqueue(c *client, item controlItem) {
	c.mu.Lock()
	switch {
	case c.closing:
	case len(c.control) >= controlQueue:
		c.slow, c.closing = true, true
		c.cancel()
	default:
		c.control = append(c.control, item)
	}
	c.mu.Unlock()
	notify(c.signal)
}

// enqueueClose queues a close after the messages already waiting; later messages are dropped.
func (h *hub) enqueueClose(c *client, code websocket.StatusCode, reason string) {
	c.mu.Lock()
	if !c.closing {
		c.closing = true
		c.control = append(c.control, controlItem{close: true, code: code, reason: reason})
	}
	c.mu.Unlock()
	notify(c.signal)
}

func notify(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// write is a client's writer goroutine, the only code that writes to its socket.
func (h *hub) write(c *client) {
	defer close(c.done)
	defer func() {
		if v := recover(); v != nil {
			h.log.Error("stream client writer panicked", zap.String("request_id", c.requestID),
				zap.Any("panic", v), zap.Stack("stack"))
			_ = c.conn.Close(websocket.StatusInternalError, "")
		}
	}()
	ticker := time.NewTicker(batchInterval)
	defer ticker.Stop()
	for {
		var open bool
		select {
		case <-c.signal:
			open = h.flush(c, false)
		case <-ticker.C:
			open = h.flush(c, true)
		case <-c.ctx.Done():
			open = h.flush(c, false) // closes as slow or as going away
		}
		if !open {
			c.mu.Lock()
			c.closing = true
			c.mu.Unlock()
			return
		}
	}
}

// flush writes the waiting control messages, then (on a tick) the pending quotes as one
// batch. Both are taken together under the lock, so a snapshot is never written after a
// quote published later. It reports whether the socket is still open.
func (h *hub) flush(c *client, withQuotes bool) bool {
	c.mu.Lock()
	control := c.control
	c.control = nil
	var quotes []Quote
	if withQuotes && len(c.pending) > 0 {
		quotes = slices.SortedFunc(maps.Values(c.pending), func(a, b Quote) int { return cmp.Compare(a.Symbol, b.Symbol) })
		clear(c.pending)
	}
	slow := c.slow
	c.mu.Unlock()

	if slow {
		return h.closeConn(c, websocket.StatusPolicyViolation, "slow_client")
	}
	if h.ctx.Err() != nil {
		return h.closeConn(c, websocket.StatusGoingAway, "")
	}
	for _, item := range control {
		switch {
		case item.close:
			return h.closeConn(c, item.code, item.reason)
		case item.isSnap:
			if !h.send(c, marshal(quotesMessage{Type: "snapshot", Data: toQuoteDTOs(item.snapshot, time.Now())})) {
				return false
			}
		default:
			if !h.send(c, item.data) {
				return false
			}
		}
	}
	if len(quotes) > 0 {
		return h.send(c, marshal(quotesMessage{Type: "quotes", Data: toQuoteDTOs(quotes, time.Now())}))
	}
	return true
}

// send writes one message within writeTimeout. A failed write closes the client: as slow when
// the write timed out or was cancelled for being slow, as going away on shutdown.
func (h *hub) send(c *client, data []byte) bool {
	ctx, cancel := context.WithTimeout(c.ctx, writeTimeout)
	err := c.conn.Write(ctx, data)
	cancel()
	switch {
	case err == nil:
		return true
	case h.ctx.Err() != nil:
		return h.closeConn(c, websocket.StatusGoingAway, "")
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled):
		return h.closeConn(c, websocket.StatusPolicyViolation, "slow_client")
	default:
		return h.closeConn(c, websocket.StatusNormalClosure, "") // the client has gone
	}
}

// closeConn closes the socket and always reports it closed.
func (h *hub) closeConn(c *client, code websocket.StatusCode, reason string) bool {
	_ = c.conn.Close(code, reason)
	h.log.Debug("stream client closed", zap.String("request_id", c.requestID),
		zap.Int("code", int(code)), zap.String("reason", reason))
	return false
}

func errorData(code string, symbols []string) []byte {
	return marshal(errorMessage{Type: "error", Code: code, Message: errorText(code), Symbols: symbols})
}

// marshal encodes our own message types, which can't fail to encode.
func marshal(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err) // a programming error: every message type is plain data
	}
	return data
}
