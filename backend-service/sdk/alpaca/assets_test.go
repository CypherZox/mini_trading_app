package alpaca

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// newHostsClient serves the data and trading hosts separately, so a test can check which one a
// call uses. A nil handler fails the test if that host is called.
func newHostsClient(t *testing.T, data, trading http.HandlerFunc) Client {
	t.Helper()
	host := func(name string, h http.HandlerFunc) string {
		if h == nil {
			h = func(_ http.ResponseWriter, r *http.Request) {
				t.Errorf("unexpected call to the %s host: %s", name, r.URL.Path)
			}
		}
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		return srv.URL
	}
	return NewClient(Config{
		DataURL:    host("data", data),
		TradingURL: host("trading", trading),
		APIKey:     "key-id",
		SecretKey:  "secret",
	})
}

// Research R1: the asset lookup takes our form and remembers Alpaca's data symbol.
func TestAsset_DecodesCrypto(t *testing.T) {
	c := newHostsClient(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/assets/BTCUSD" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("APCA-API-KEY-ID") != "key-id" || r.Header.Get("APCA-API-SECRET-KEY") != "secret" {
			t.Error("missing key headers")
		}
		_, _ = w.Write([]byte(`{"id":"276e","class":"crypto","exchange":"CRYPTO","symbol":"BTC/USD","status":"active","tradable":true}`))
	})

	a, err := c.Asset(context.Background(), "BTCUSD")

	if err != nil {
		t.Fatal(err)
	}
	if a.Class != ClassCrypto || a.Exchange != "CRYPTO" || a.Status != "active" || a.dataSymbol != "BTC/USD" {
		t.Errorf("asset = %+v", a)
	}
}

func TestAsset_DecodesStockWithDot(t *testing.T) {
	c := newHostsClient(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/v2/assets/BRK.B" {
			t.Errorf("path = %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"class":"us_equity","exchange":"NYSE","symbol":"BRK.B","status":"active"}`))
	})

	a, err := c.Asset(context.Background(), "BRK.B")

	if err != nil || a.Class != ClassUSEquity || a.dataSymbol != "BRK.B" {
		t.Fatalf("Asset = %+v, %v", a, err)
	}
}

// Research R10: an unknown symbol is ErrNotFound, not a generic failure.
func TestAsset_NotFound(t *testing.T) {
	c := newHostsClient(t, nil, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":40410000,"message":"asset not found"}`))
	})

	if _, err := c.Asset(context.Background(), "NOSUCH"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestAsset_ServerError(t *testing.T) {
	c := newHostsClient(t, nil, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := c.Asset(context.Background(), "AAPL")

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusInternalServerError || errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want *APIError 500", err)
	}
}
