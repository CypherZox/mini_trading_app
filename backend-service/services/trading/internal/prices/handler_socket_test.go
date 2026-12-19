package prices_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/pkg/middleware"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/prices"
	"github.com/coder/websocket"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// These tests use real sockets for what needs no waiting on time (research R10). They
// synchronise on messages, with a timeout only so a broken test fails instead of hanging.

const socketTimeout = 5 * time.Second

// newServer serves the stream route behind the app's shared middleware.
// expectDrop expects one service.Drop and returns a channel closed when it happens, so a test
// can wait for the handler to finish before ending.
func expectDrop(f *handlerFixture) chan struct{} {
	dropped := make(chan struct{})
	f.svc.EXPECT().Drop(gomock.Any()).Do(func(uint64) { close(dropped) })
	return dropped
}

func waitDrop(t *testing.T, dropped chan struct{}) {
	t.Helper()
	select {
	case <-dropped:
	case <-time.After(socketTimeout):
		t.Fatal("service.Drop not called after the socket closed")
	}
}

func newServer(t *testing.T, f *handlerFixture) string {
	t.Helper()
	mux := http.NewServeMux()
	for _, r := range prices.NewRoutes(f.h) {
		mux.Handle(r.Pattern, r.Handler)
	}
	srv := httptest.NewServer(middleware.Chain(mux,
		middleware.RequestID(), middleware.Logging(zap.NewNop()), middleware.Recover(zap.NewNop())))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/stream"
}

func dial(t *testing.T, url string, header http.Header) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), socketTimeout)
	defer cancel()
	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header})
}

func read(t *testing.T, c *websocket.Conn) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), socketTimeout)
	defer cancel()
	_, data, err := c.Read(ctx)
	return string(data), err
}

func write(t *testing.T, c *websocket.Conn, s string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), socketTimeout)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, []byte(s)); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// FR-019, FR-028: the upgrade works through the shared middleware; auth gets ready; closing
// the socket drops the client's subscriptions (FR-025).
func TestSocket_UpgradeAuthAndDisconnect(t *testing.T) {
	f := newHandlerFixture(t)
	f.verifier.EXPECT().VerifyWithExpiry("good").Return(userA, time.Now().Add(time.Hour), nil)
	dropped := expectDrop(f)
	url := newServer(t, f)

	c, _, err := dial(t, url, nil) // no Origin, like a native app
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	write(t, c, `{"type":"auth","token":"good"}`)
	if got, err := read(t, c); err != nil || got != `{"type":"ready"}` {
		t.Fatalf("got %q, %v; want ready", got, err)
	}

	_ = c.Close(websocket.StatusNormalClosure, "")
	waitDrop(t, dropped)
}

// Research R11: a browser origin that isn't the host or allowed is refused before the upgrade.
func TestSocket_OriginRefused(t *testing.T) {
	f := newHandlerFixture(t, "localhost:8081")
	url := newServer(t, f)

	_, res, err := dial(t, url, http.Header{"Origin": {"https://evil.example"}})
	if err == nil {
		t.Fatal("dial succeeded, want refused")
	}
	if res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("response = %v, want 403", res)
	}
}

// Research R11: an origin listed in ALLOWED_ORIGINS is accepted.
func TestSocket_OriginAllowed(t *testing.T) {
	f := newHandlerFixture(t, "localhost:8081")
	dropped := expectDrop(f)
	url := newServer(t, f)

	c, _, err := dial(t, url, http.Header{"Origin": {"http://localhost:8081"}})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = c.CloseNow()
	waitDrop(t, dropped)
}

// Research R15: a message over 4096 bytes closes the socket with 1009.
func TestSocket_MessageTooBig(t *testing.T) {
	f := newHandlerFixture(t)
	dropped := expectDrop(f)
	url := newServer(t, f)
	c, _, err := dial(t, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	write(t, c, `{"type":"auth","token":"`+strings.Repeat("x", 5000)+`"}`)
	_, err = read(t, c)
	if code := websocket.CloseStatus(err); code != websocket.StatusMessageTooBig {
		t.Fatalf("read error %v (close code %v), want close 1009", err, code)
	}
	waitDrop(t, dropped)
}
