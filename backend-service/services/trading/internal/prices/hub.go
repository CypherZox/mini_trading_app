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
	// maxWaitingMinutes bounds a client's unsent minute candles per symbol (feature 006
	// research R7). A client this far behind is normally closed as slow long before.
	maxWaitingMinutes = 120
	writeTimeout      = 5 * time.Second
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
	// PublishBar queues b for every client tracking b.Symbol's candles: the latest version
	// per (symbol, kind, time), distinct candles kept. It returns how many waiting candles
	// were dropped by the bounds (research R7).
	PublishBar(b Bar) (dropped int)
	// Unavailable tells each tracking client which of symbols will get no price.
	Unavailable(symbols []string)
	// Status tells every ready client the upstream state, and remembers it for new ones.
	Status(s Status)
	// Snapshot sends a client the prices it just subscribed to.
	Snapshot(clientID uint64, quotes []Quote)
	// SendError sends a client an error that leaves the socket open.
	SendError(clientID uint64, code string, symbols []string)
	// SendChannelError is SendError for a refusal on a channel other than prices: the error
	// names the channel.
	SendChannelError(clientID uint64, code string, symbols []string, ch Channel)
	// Track and Untrack change which symbols' quotes a client receives.
	Track(clientID uint64, symbols []string)
	Untrack(clientID uint64, symbols []string)
	// TrackBars and UntrackBars change which symbols' candles a client receives,
	// independently of its quotes.
	TrackBars(clientID uint64, symbols []string)
	UntrackBars(clientID uint64, symbols []string)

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

	// barSymbols is guarded by the hub's mu, like symbols.
	barSymbols map[string]bool

	// Guarded by mu: candles waiting for the next tick, latest version per key.
	pendingBars    map[barKey]Bar
	waitingMinutes map[string]int    // symbol → minute keys in pendingBars
	waitingDaily   map[string]barKey // symbol → its one daily key in pendingBars
}

// barKey identifies one candle; versions of the same candle share it.
type barKey struct {
	symbol string
	kind   BarKind
	time   int64 // Unix seconds
}

type hub struct {
	log    *zap.Logger
	ctx    context.Context // ends at CloseAll
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu       sync.RWMutex
	nextID   uint64
	clients  map[uint64]*client
	index    map[string]map[uint64]*client // symbol → clients tracking its quotes
	barIndex map[string]map[uint64]*client // symbol → clients tracking its candles
	status   Status
}

func NewHub(log *zap.Logger) Hub {
	ctx, cancel := context.WithCancel(context.Background())
	return &hub{
		log:      log,
		ctx:      ctx,
		cancel:   cancel,
		clients:  map[uint64]*client{},
		index:    map[string]map[uint64]*client{},
		barIndex: map[string]map[uint64]*client{},
		status:   StatusLive,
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
		pending: map[string]Quote{}, symbols: map[string]bool{}, barSymbols: map[string]bool{},
		pendingBars: map[barKey]Bar{}, waitingMinutes: map[string]int{}, waitingDaily: map[string]barKey{},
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

func (h *hub) PublishBar(b Bar) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	dropped := 0
	for _, c := range h.barIndex[b.Symbol] {
		c.mu.Lock()
		if !c.closing {
			dropped += c.queueBar(b)
		}
		c.mu.Unlock()
	}
	return dropped
}

// queueBar adds b to the waiting candles and returns how many it pushed out. The caller
// holds c.mu.
func (c *client) queueBar(b Bar) int {
	key := barKey{symbol: b.Symbol, kind: b.Kind, time: b.Time.Unix()}
	if _, ok := c.pendingBars[key]; ok {
		c.pendingBars[key] = b // a newer version of the same candle: never a drop
		return 0
	}
	if b.Kind == BarDaily {
		old, had := c.waitingDaily[b.Symbol]
		delete(c.pendingBars, old)
		c.waitingDaily[b.Symbol] = key
		c.pendingBars[key] = b
		if had {
			return 1
		}
		return 0
	}
	if c.waitingMinutes[b.Symbol] < maxWaitingMinutes {
		c.waitingMinutes[b.Symbol]++
		c.pendingBars[key] = b
		return 0
	}
	oldest := key
	for k := range c.pendingBars {
		if k.symbol == b.Symbol && k.kind == BarMinute && k.time < oldest.time {
			oldest = k
		}
	}
	if oldest != key { // the new minute isn't the oldest: it takes the oldest's place
		delete(c.pendingBars, oldest)
		c.pendingBars[key] = b
	}
	return 1
}

// dropWaitingBars forgets a symbol's waiting candles. The caller holds c.mu.
func (c *client) dropWaitingBars(symbol string) {
	for k := range c.pendingBars {
		if k.symbol == symbol {
			delete(c.pendingBars, k)
		}
	}
	delete(c.waitingMinutes, symbol)
	delete(c.waitingDaily, symbol)
}

func (h *hub) Unavailable(symbols []string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	// A client tracking a symbol on both channels hears about it once (research R6).
	perClient := map[*client][]string{}
	for _, sym := range symbols {
		seen := map[*client]bool{}
		for _, idx := range []map[string]map[uint64]*client{h.index, h.barIndex} {
			for _, c := range idx[sym] {
				if !seen[c] {
					seen[c] = true
					perClient[c] = append(perClient[c], sym)
				}
			}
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

func (h *hub) SendChannelError(clientID uint64, code string, symbols []string, ch Channel) {
	if c := h.client(clientID); c != nil {
		h.enqueue(c, controlItem{data: marshal(errorMessage{
			Type: "error", Code: code, Message: errorText(code), Symbols: symbols, Channel: ch.String(),
		})})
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

func (h *hub) TrackBars(clientID uint64, symbols []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.clients[clientID]
	if c == nil {
		return
	}
	for _, sym := range symbols {
		if h.barIndex[sym] == nil {
			h.barIndex[sym] = map[uint64]*client{}
		}
		h.barIndex[sym][c.id] = c
		c.barSymbols[sym] = true
	}
}

func (h *hub) UntrackBars(clientID uint64, symbols []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.clients[clientID]; c != nil {
		h.untrackBars(c, symbols)
	}
}

func (h *hub) untrackBars(c *client, symbols []string) {
	for _, sym := range symbols {
		delete(h.barIndex[sym], c.id)
		if len(h.barIndex[sym]) == 0 {
			delete(h.barIndex, sym)
		}
		delete(c.barSymbols, sym)
		c.mu.Lock()
		c.dropWaitingBars(sym)
		c.mu.Unlock()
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
		h.untrackBars(c, slices.Collect(maps.Keys(c.barSymbols)))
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

// flush writes the waiting control messages, then (on a tick) the waiting candles as one bars
// message and the pending quotes as one batch. All are taken together under the lock, so a
// snapshot is never written after a quote published later. It reports whether the socket is
// still open.
func (h *hub) flush(c *client, withQuotes bool) bool {
	c.mu.Lock()
	control := c.control
	c.control = nil
	var quotes []Quote
	if withQuotes && len(c.pending) > 0 {
		quotes = slices.SortedFunc(maps.Values(c.pending), func(a, b Quote) int { return cmp.Compare(a.Symbol, b.Symbol) })
		clear(c.pending)
	}
	var bars []Bar
	if withQuotes && len(c.pendingBars) > 0 {
		bars = slices.SortedFunc(maps.Values(c.pendingBars), compareBars)
		clear(c.pendingBars)
		clear(c.waitingMinutes)
		clear(c.waitingDaily)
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
	if len(bars) > 0 && !h.send(c, marshal(barsMessage{Type: "bars", Data: toBarDTOs(bars)})) {
		return false
	}
	if len(quotes) > 0 {
		return h.send(c, marshal(quotesMessage{Type: "quotes", Data: toQuoteDTOs(quotes, time.Now())}))
	}
	return true
}

// compareBars orders a bars message: by symbol, minute candles before the daily one, then time.
func compareBars(a, b Bar) int {
	rank := func(k BarKind) int {
		if k == BarDaily {
			return 1
		}
		return 0
	}
	return cmp.Or(cmp.Compare(a.Symbol, b.Symbol), cmp.Compare(rank(a.Kind), rank(b.Kind)), a.Time.Compare(b.Time))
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
