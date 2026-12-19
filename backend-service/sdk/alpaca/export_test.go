package alpaca

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// StreamConn exposes the stream's connection seam to package alpaca_test.
type StreamConn = streamConn

// NewTestStream builds a Stream whose reconnect delays start at base instead of 1 s. A nil dial
// uses the real WebSocket dialer.
func NewTestStream(cfg Config, log *zap.Logger, dial func(ctx context.Context) (StreamConn, error), base time.Duration) Stream {
	s := newStream(cfg, log)
	if dial != nil {
		s.dial = dial
	}
	s.backoffBase = base
	return s
}
