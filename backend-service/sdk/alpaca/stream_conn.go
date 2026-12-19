package alpaca

import (
	"context"
	"fmt"

	"github.com/coder/websocket"
)

// streamReadLimit bounds one frame from Alpaca; busy symbols batch many trades into one array.
const streamReadLimit = 1 << 20

// streamConn is what the stream needs from a WebSocket. Tests swap in a channel-backed fake,
// because a real socket can't be used with fake time. Read must close the connection when its
// context is cancelled, as the library's does.
type streamConn interface {
	Read(ctx context.Context) ([]byte, error)
	Write(ctx context.Context, data []byte) error
	Close() error
}

type wsConn struct{ c *websocket.Conn }

func (w wsConn) Read(ctx context.Context) ([]byte, error) {
	_, data, err := w.c.Read(ctx)
	return data, err
}

func (w wsConn) Write(ctx context.Context, data []byte) error {
	return w.c.Write(ctx, websocket.MessageText, data)
}

// Close skips the close handshake: it can wait up to 10 s on a dead network, and Alpaca
// doesn't need it.
func (w wsConn) Close() error { return w.c.CloseNow() }

func (s *stream) dialWebSocket(ctx context.Context) (streamConn, error) {
	ctx, cancel := context.WithTimeout(ctx, authWait)
	defer cancel()
	c, _, err := websocket.Dial(ctx, s.cfg.StreamURL, nil)
	if err != nil {
		return nil, fmt.Errorf("alpaca stream: dial: %w", err)
	}
	c.SetReadLimit(streamReadLimit)
	return wsConn{c}, nil
}
