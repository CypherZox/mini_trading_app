// Package alpaca is the only place that knows Alpaca's URLs, headers and JSON shapes.
package alpaca

//go:generate go tool mockgen -source=client.go -destination=mocks/client.go -package=mocks

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultTimeout = 5 * time.Second

type Config struct {
	DataURL    string // e.g. https://data.alpaca.markets
	TradingURL string // e.g. https://paper-api.alpaca.markets (assets, calendar)
	StreamURL  string // e.g. wss://stream.data.alpaca.markets/v2/iex
	APIKey     string
	SecretKey  string
	Timeout    time.Duration // defaults to 5s
}

type Client interface {
	MostActives(ctx context.Context, by string, top int) (MostActivesResponse, error)
	// Asset looks a symbol up on the trading host; ErrNotFound when unknown.
	Asset(ctx context.Context, symbol string) (Asset, error)
	// StockBars and CryptoBars return bars for an Asset from Asset, oldest first; end is
	// inclusive. ErrPageLimit comes with the bars read when there are too many pages.
	StockBars(ctx context.Context, a Asset, timeframe string, start, end time.Time) ([]Bar, error)
	CryptoBars(ctx context.Context, a Asset, timeframe string, start, end time.Time) ([]Bar, error)
	// BarsBefore reads up to limit bars in descending order, strictly before the cursor.
	BarsBefore(ctx context.Context, a Asset, timeframe string, before time.Time, limit int) ([]Bar, error)
	// Calendar returns NYSE trading days from start to end, dates inclusive.
	Calendar(ctx context.Context, start, end time.Time) ([]CalendarDay, error)
	// Snapshots returns US stocks' latest trade, quote and daily bars (IEX) in one call;
	// symbols Alpaca has no stock data for are absent.
	Snapshots(ctx context.Context, symbols []string) (SnapshotsResponse, error)
}

// APIError is a non-2xx response. It holds no response text, so it is safe to log.
type APIError struct {
	Status int
	Code   string // Alpaca's "code" field, when the body has one
	// RetryAfter is how long Alpaca asked us to wait (429s); 0 when it didn't say.
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("alpaca: status %d, code %s", e.Status, e.Code)
	}
	return fmt.Sprintf("alpaca: status %d", e.Status)
}

type client struct {
	cfg  Config
	http *http.Client
}

func NewClient(cfg Config) Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	cfg.DataURL = strings.TrimRight(cfg.DataURL, "/")
	cfg.TradingURL = strings.TrimRight(cfg.TradingURL, "/")
	return &client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

// get sends an authenticated GET to base (the data or trading host) and decodes a 2xx JSON
// body into out.
func (c *client) get(ctx context.Context, base, path string, query url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+query.Encode(), nil)
	if err != nil {
		return fmt.Errorf("alpaca: build request %s: %w", path, err)
	}
	req.Header.Set("APCA-API-KEY-ID", c.cfg.APIKey)
	req.Header.Set("APCA-API-SECRET-KEY", c.cfg.SecretKey)
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		// Path only: the full URL could carry query values we don't want in logs.
		return fmt.Errorf("alpaca: GET %s: %w", path, err)
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode > 299 {
		return &APIError{
			Status:     res.StatusCode,
			Code:       errorCode(res.Body),
			RetryAfter: retryAfter(res.Header, time.Now()),
		}
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("alpaca: decode %s: %w", path, err)
	}
	return nil
}

// errorCode reads Alpaca's optional "code" field, which is a number on some endpoints and a string on others.
func errorCode(body io.Reader) string {
	var v struct {
		Code json.RawMessage `json:"code"`
	}
	if json.NewDecoder(io.LimitReader(body, 4<<10)).Decode(&v) != nil || len(v.Code) == 0 {
		return ""
	}
	return strings.Trim(string(v.Code), `"`)
}

const maxRetryAfter = 60 * time.Second

// retryAfter reads Retry-After (seconds) or, failing that, X-RateLimit-Reset (a Unix time,
// which is what Alpaca documents), clamped to 1–60 s. It returns 0 when neither is usable.
func retryAfter(h http.Header, now time.Time) time.Duration {
	var d time.Duration
	if secs, err := strconv.Atoi(h.Get("Retry-After")); err == nil {
		d = time.Duration(secs) * time.Second
	} else if reset, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64); err == nil {
		d = time.Unix(reset, 0).Sub(now)
	} else {
		return 0
	}
	return min(max(d, time.Second), maxRetryAfter)
}
