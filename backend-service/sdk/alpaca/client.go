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
	"strings"
	"time"
)

const defaultTimeout = 5 * time.Second

type Config struct {
	DataURL   string // e.g. https://data.alpaca.markets
	APIKey    string
	SecretKey string
	Timeout   time.Duration // defaults to 5s
}

type Client interface {
	MostActives(ctx context.Context, by string, top int) (MostActivesResponse, error)
}

// APIError is a non-2xx response. It holds no response text, so it is safe to log.
type APIError struct {
	Status int
	Code   string // Alpaca's "code" field, when the body has one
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
	return &client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

// get sends an authenticated GET to the data host and decodes a 2xx JSON body into out.
func (c *client) get(ctx context.Context, path string, query url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.DataURL+path+"?"+query.Encode(), nil)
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
		return &APIError{Status: res.StatusCode, Code: errorCode(res.Body)}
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
