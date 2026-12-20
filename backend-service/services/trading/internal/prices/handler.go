package prices

//go:generate go tool mockgen -source=handler.go -destination=mocks/handler_mock.go -package=mocks

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/httpx"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/symbol"
	"github.com/coder/websocket"
	"go.uber.org/zap"
)

const (
	authTimeout          = 5 * time.Second // FR-028
	maxMessageBytes      = 4096            // research R15
	maxSymbolsPerMessage = 30              // research R15
)

// TokenVerifier checks an access token and says when it expires. Bound to feature 003's
// token issuer in app.go.
type TokenVerifier interface {
	VerifyWithExpiry(token string) (userID string, expiresAt time.Time, err error)
}

type HandlerConfig struct {
	// AllowedOrigins are extra browser origins (host patterns) besides the request's host.
	AllowedOrigins []string
}

type Handler interface {
	// Stream upgrades GET /v1/stream to a WebSocket and serves it.
	Stream(w http.ResponseWriter, r *http.Request)
	// Serve runs one client connection until it closes.
	Serve(ctx context.Context, conn ClientConn, requestID string)
}

type handler struct {
	svc      Service
	hub      Hub
	verifier TokenVerifier
	origins  []string
	log      *zap.Logger
}

func NewHandler(svc Service, hub Hub, v TokenVerifier, cfg HandlerConfig, log *zap.Logger) Handler {
	return &handler{svc: svc, hub: hub, verifier: v, origins: cfg.AllowedOrigins, log: log}
}

func (h *handler) Stream(w http.ResponseWriter, r *http.Request) {
	requestID := w.Header().Get(httpx.RequestIDHeader)
	// Accept refuses a browser Origin that is neither the request host nor allowed (403), and
	// answers a non-WebSocket request with an HTTP error.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns:  h.origins,
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		h.log.Debug("stream upgrade refused", zap.String("request_id", requestID))
		return
	}
	c.SetReadLimit(maxMessageBytes) // larger messages close the socket with 1009
	h.Serve(r.Context(), wsClientConn{c}, requestID)
}

func (h *handler) Serve(ctx context.Context, conn ClientConn, requestID string) {
	id := h.hub.Register(conn, requestID)
	h.log.Debug("stream client connected", zap.String("request_id", requestID))

	ctx, cancel := context.WithCancel(ctx)
	msgs := make(chan []byte)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			select {
			case msgs <- data:
			case <-ctx.Done():
				return
			}
		}
	}()
	defer func() {
		h.svc.Drop(id)   // FR-025
		h.hub.Remove(id) // closes the socket if it is still open, after any queued close
		cancel()
		<-readerDone
		h.log.Debug("stream client finished", zap.String("request_id", requestID))
	}()

	s := &session{h: h, id: id}
	authTimer := time.NewTimer(authTimeout)
	defer authTimer.Stop()
	authC := authTimer.C
	for {
		select {
		case data := <-msgs:
			if !s.handle(data) {
				return
			}
			if s.userID != "" {
				authC = nil
			}
		case <-authC:
			h.hub.CloseWithError(id, codeUnauthorized)
			return
		case <-s.expiry:
			h.hub.CloseWithError(id, codeTokenExpired)
			return
		case <-readerDone:
			return // the client went away, or the hub closed the socket
		}
	}
}

// session is one connection's state; only the handler's loop touches it.
type session struct {
	h      *handler
	id     uint64
	userID string
	timer  *time.Timer
	expiry <-chan time.Time
}

// handle processes one client message. It returns false when the connection must end (a
// close has been queued).
func (s *session) handle(data []byte) bool {
	var m clientMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return s.reject(codeBadRequest)
	}
	if m.Type == "auth" {
		return s.auth(m.Token)
	}
	if s.userID == "" {
		return s.reject(codeUnauthorized) // FR-028: auth must come first
	}
	switch m.Type {
	case "subscribe", "unsubscribe":
		ch, chOK := parseChannels(m.Channels)
		valid, invalid, ok := normalize(m.Symbols)
		if !ok || !chOK {
			s.h.hub.SendError(s.id, codeBadRequest, nil)
			return true
		}
		if len(invalid) > 0 {
			s.h.hub.SendError(s.id, codeInvalidSymbol, invalid)
		}
		// Prices, then quotes, then bars (research R8), so a message's prices take room first.
		// Subscribing quotes subscribes prices too: quote ticks reach a client through its
		// price subscription (owner decision 2026-12-20).
		subscribing := m.Type == "subscribe"
		if ch.prices || (subscribing && ch.quotes) {
			if !subscribing {
				if len(valid) > 0 {
					s.h.svc.Unsubscribe(s.id, valid) // also releases the client's quotes on them
				}
			} else if refused := s.h.svc.Subscribe(s.id, valid); len(refused) > 0 { // always answered by a snapshot
				s.h.hub.SendError(s.id, codeSymbolLimit, refused)
			}
		}
		if ch.quotes && len(valid) > 0 {
			if !subscribing {
				if !ch.prices {
					s.h.svc.UnsubscribeQuotes(s.id, valid)
				}
			} else if refused := s.h.svc.SubscribeQuotes(s.id, valid); len(refused) > 0 {
				s.h.hub.SendChannelError(s.id, codeSymbolLimit, refused, ChannelQuotes)
			}
		}
		if ch.bars && len(valid) > 0 {
			if m.Type == "unsubscribe" {
				s.h.svc.UnsubscribeBars(s.id, valid)
			} else if refused := s.h.svc.SubscribeBars(s.id, valid); len(refused) > 0 {
				s.h.hub.SendChannelError(s.id, codeSymbolLimit, refused, ChannelBars)
			}
		}
	default:
		s.h.hub.SendError(s.id, codeBadRequest, nil)
	}
	return true
}

// reject answers a bad message: before auth it ends the connection, after it doesn't.
func (s *session) reject(code string) bool {
	if s.userID == "" {
		s.h.hub.CloseWithError(s.id, codeUnauthorized)
		return false
	}
	s.h.hub.SendError(s.id, code, nil)
	return true
}

// auth checks a first or fresh token and moves the socket's expiry to the token's (FR-029).
// A socket belongs to one user: a token for another user ends it (research R9).
func (s *session) auth(token string) bool {
	userID, expiresAt, err := s.h.verifier.VerifyWithExpiry(token)
	if err != nil || (s.userID != "" && userID != s.userID) {
		s.h.hub.CloseWithError(s.id, codeUnauthorized)
		return false
	}
	first := s.userID == ""
	s.userID = userID
	if s.timer == nil {
		s.timer = time.NewTimer(time.Until(expiresAt))
		s.expiry = s.timer.C
	} else {
		s.timer.Reset(time.Until(expiresAt))
	}
	if first {
		s.h.hub.Ready(s.id)
	}
	return true
}

// channels is which channels a subscribe or unsubscribe names.
type channels struct{ prices, quotes, bars bool }

// parseChannels reads a subscribe or unsubscribe's channels: absent means prices only. ok is
// false for anything but a non-empty list of "prices", "quotes" and "bars"; repeats are
// ignored.
func parseChannels(raw json.RawMessage) (ch channels, ok bool) {
	if len(raw) == 0 {
		return channels{prices: true}, true
	}
	var names []string
	if json.Unmarshal(raw, &names) != nil || len(names) == 0 {
		return channels{}, false
	}
	for _, n := range names {
		switch n {
		case ChannelPrices.String():
			ch.prices = true
		case ChannelQuotes.String():
			ch.quotes = true
		case ChannelBars.String():
			ch.bars = true
		default:
			return channels{}, false
		}
	}
	return ch, true
}

// normalize checks a message's symbols: ok is false for none or too many. Valid symbols are
// upper-cased and deduplicated; invalid ones are returned as sent.
func normalize(symbols []string) (valid, invalid []string, ok bool) {
	if len(symbols) == 0 || len(symbols) > maxSymbolsPerMessage {
		return nil, nil, false
	}
	seen := map[string]bool{}
	for _, raw := range symbols {
		sym, err := symbol.Normalize(raw)
		switch {
		case err != nil:
			invalid = append(invalid, raw)
		case !seen[sym]:
			seen[sym] = true
			valid = append(valid, sym)
		}
	}
	return valid, invalid, true
}

// wsClientConn adapts the library's connection to ClientConn.
type wsClientConn struct{ c *websocket.Conn }

func (w wsClientConn) Read(ctx context.Context) ([]byte, error) {
	_, data, err := w.c.Read(ctx)
	return data, err
}

func (w wsClientConn) Write(ctx context.Context, data []byte) error {
	return w.c.Write(ctx, websocket.MessageText, data)
}

func (w wsClientConn) Close(code websocket.StatusCode, reason string) error {
	return w.c.Close(code, reason)
}
