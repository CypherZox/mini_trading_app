package bars_test

import (
	"errors"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/bars"
	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/symbol"
)

// FR-003 to FR-007, FR-031, research R6.
func TestParseQuery(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	unix := func(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) }
	from, to := now.Add(-24*time.Hour), now.Add(-time.Hour)
	window := func(res, f, t string) url.Values {
		v := url.Values{}
		for k, x := range map[string]string{"resolution": res, "from": f, "to": t} {
			if x != "-" {
				v.Set(k, x)
			}
		}
		return v
	}

	cases := []struct {
		name    string
		symbol  string
		query   url.Values
		want    bars.Query
		wantErr error
	}{
		{"period", "aapl", url.Values{"period": {"1D"}},
			bars.Query{Symbol: "AAPL", Period: bars.Period1D, Resolution: bars.Res5Min}, nil},
		{"every period", "BTCUSD", url.Values{"period": {"5Y"}},
			bars.Query{Symbol: "BTCUSD", Period: bars.Period5Y, Resolution: bars.Res1Week}, nil},
		{"window", "brk.b", window("1Hour", unix(from), unix(to)),
			bars.Query{Symbol: "BRK.B", Resolution: bars.Res1Hour, From: from, To: to}, nil},
		{"to 60s ahead is clock skew", "AAPL", window("5Min", unix(from), unix(now.Add(60*time.Second))),
			bars.Query{Symbol: "AAPL", Resolution: bars.Res5Min, From: from, To: now.Add(60 * time.Second)}, nil},

		{"bad symbol", "a b", url.Values{"period": {"1D"}}, bars.Query{}, symbol.ErrInvalid},
		{"bad symbol wins over bad query", "a/b", url.Values{}, bars.Query{}, symbol.ErrInvalid},
		{"neither", "AAPL", url.Values{}, bars.Query{}, bars.ErrInvalidQuery},
		{"both", "AAPL", url.Values{"period": {"1D"}, "resolution": {"5Min"}}, bars.Query{}, bars.ErrInvalidQuery},
		{"period with from", "AAPL", url.Values{"period": {"1D"}, "from": {"1"}}, bars.Query{}, bars.ErrInvalidQuery},
		{"unknown period", "AAPL", url.Values{"period": {"2D"}}, bars.Query{}, bars.ErrInvalidPeriod},
		{"empty period", "AAPL", url.Values{"period": {""}}, bars.Query{}, bars.ErrInvalidPeriod},
		{"lower-case period", "AAPL", url.Values{"period": {"1d"}}, bars.Query{}, bars.ErrInvalidPeriod},
		{"unknown resolution", "AAPL", window("2Min", unix(from), unix(to)), bars.Query{}, bars.ErrInvalidResolution},
		{"15Min is not offered", "AAPL", window("15Min", unix(from), unix(to)), bars.Query{}, bars.ErrInvalidResolution},
		{"no resolution", "AAPL", window("-", unix(from), unix(to)), bars.Query{}, bars.ErrInvalidWindow},
		{"no from", "AAPL", window("5Min", "-", unix(to)), bars.Query{}, bars.ErrInvalidWindow},
		{"no to", "AAPL", window("5Min", unix(from), "-"), bars.Query{}, bars.ErrInvalidWindow},
		{"resolution only", "AAPL", window("5Min", "-", "-"), bars.Query{}, bars.ErrInvalidWindow},
		{"from not an integer", "AAPL", window("5Min", "12.5", unix(to)), bars.Query{}, bars.ErrInvalidWindow},
		{"to not a number", "AAPL", window("5Min", unix(from), "soon"), bars.Query{}, bars.ErrInvalidWindow},
		{"from equals to", "AAPL", window("5Min", unix(to), unix(to)), bars.Query{}, bars.ErrInvalidWindow},
		{"from after to", "AAPL", window("5Min", unix(to), unix(from)), bars.Query{}, bars.ErrInvalidWindow},
		{"to 61s ahead", "AAPL", window("5Min", unix(from), unix(now.Add(61*time.Second))), bars.Query{}, bars.ErrInvalidWindow},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := bars.ParseQuery(c.symbol, c.query, now)

			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("err = %v, want %v", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if got.Symbol != c.want.Symbol || got.Period != c.want.Period || got.Resolution != c.want.Resolution ||
				!got.From.Equal(c.want.From) || !got.To.Equal(c.want.To) {
				t.Errorf("Query = %+v, want %+v", got, c.want)
			}
		})
	}
}

// Feature 006 FR-040, research R9: 1Min is accepted for explicit windows only.
func TestParseQuery_OneMinute(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	from, to := now.Add(-10*time.Minute), now
	q := url.Values{"resolution": {"1Min"}, "from": {strconv.FormatInt(from.Unix(), 10)}, "to": {strconv.FormatInt(to.Unix(), 10)}}
	got, err := bars.ParseQuery("aapl", q, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Symbol != "AAPL" || got.Resolution != bars.Res1Min || got.Period != "" || !got.From.Equal(from) || !got.To.Equal(to) {
		t.Errorf("got %+v, want AAPL 1Min from %s to %s", got, from, to)
	}

	if _, err := bars.ParseQuery("AAPL", url.Values{"period": {"1D"}, "resolution": {"1Min"}}, now); !errors.Is(err, bars.ErrInvalidQuery) {
		t.Errorf("period with 1Min: err = %v, want ErrInvalidQuery", err)
	}
	if bars.Res1Min.Duration() != time.Minute {
		t.Errorf("1Min duration = %v, want 1m", bars.Res1Min.Duration())
	}
}
