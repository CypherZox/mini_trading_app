package bars

import (
	"net/url"
	"strconv"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/symbol"
)

// clockSkew is how far in the future an explicit window may end, for phones whose clocks run
// slightly ahead (research R6).
const clockSkew = 60 * time.Second

// ParseQuery validates a request: a period, or a resolution with from and to in Unix seconds.
// Checks run in a fixed order, so each bad request gets one predictable error (research R6).
func ParseQuery(rawSymbol string, q url.Values, now time.Time) (Query, error) {
	sym, err := symbol.Normalize(rawSymbol)
	if err != nil {
		return Query{}, err
	}
	if q.Has("before") {
		if q.Has("period") || q.Has("from") || q.Has("to") || len(q["before"]) != 1 || len(q["resolution"]) != 1 {
			return Query{}, ErrInvalidQuery
		}
		res := Resolution(q.Get("resolution"))
		if res.Duration() == 0 || res == Res1Min {
			return Query{}, ErrInvalidResolution
		}
		before, err := strconv.ParseInt(q.Get("before"), 10, 64)
		if err != nil || before <= 0 || before > now.Add(clockSkew).Unix() {
			return Query{}, ErrInvalidWindow
		}
		return Query{Symbol: sym, Resolution: res, Before: time.Unix(before, 0).UTC()}, nil
	}

	explicit := q.Has("resolution") || q.Has("from") || q.Has("to")
	if q.Has("period") == explicit {
		return Query{}, ErrInvalidQuery
	}

	if !explicit {
		p := Period(q.Get("period"))
		if p.Resolution() == "" {
			return Query{}, ErrInvalidPeriod
		}
		return Query{Symbol: sym, Period: p, Resolution: p.Resolution()}, nil
	}

	res := Resolution(q.Get("resolution"))
	if q.Has("resolution") && res.Duration() == 0 {
		return Query{}, ErrInvalidResolution
	}
	if !q.Has("resolution") || !q.Has("from") || !q.Has("to") {
		return Query{}, ErrInvalidWindow
	}
	from, err1 := strconv.ParseInt(q.Get("from"), 10, 64)
	to, err2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if err1 != nil || err2 != nil || from >= to || time.Unix(to, 0).After(now.Add(clockSkew)) {
		return Query{}, ErrInvalidWindow
	}
	return Query{Symbol: sym, Resolution: res, From: time.Unix(from, 0), To: time.Unix(to, 0)}, nil
}
