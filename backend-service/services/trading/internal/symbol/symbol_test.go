package symbol_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/symbol"
)

// Watchlist FR-030, FR-031 and bars FR-007: format only, returned upper-case.
func TestNormalize(t *testing.T) {
	valid := map[string]string{
		"AAPL":                  "AAPL",
		"brk.b":                 "BRK.B",
		"BTC-USD":               "BTC-USD",
		"a":                     "A",
		strings.Repeat("x", 15): strings.Repeat("X", 15),
	}
	for in, want := range valid {
		got, err := symbol.Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	invalid := []string{"", strings.Repeat("X", 16), "AA PL", "$AAPL", "/", "a/b", ".", "..", "ÄPPLE", "ß", "AA\tPL"}
	for _, in := range invalid {
		got, err := symbol.Normalize(in)
		if !errors.Is(err, symbol.ErrInvalid) || got != "" {
			t.Errorf("Normalize(%q) = %q, %v; want ErrInvalid", in, got, err)
		}
	}
}
