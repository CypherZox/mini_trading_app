package alpaca

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// Research R4: the v3 calendar on the trading host, session edges with offsets.
func TestCalendar_QueryAndDecode(t *testing.T) {
	c := newHostsClient(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/calendar/XNYS" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("APCA-API-KEY-ID") != "key-id" {
			t.Error("missing key headers")
		}
		wantQuery(t, r.URL.Query(), map[string]string{"start": "2026-11-01", "end": "2026-11-30", "timezone": "UTC"})
		_, _ = w.Write([]byte(`{"market":{"mic":"XNYS"},"calendar":[
			{"date":"2026-11-25","pre_start":"2026-11-25T09:00:00Z","core_start":"2026-11-25T14:30:00Z","core_end":"2026-11-25T21:00:00Z","post_end":"2026-11-26T01:00:00Z"},
			{"date":"2026-11-27","pre_start":"2026-11-27T04:00:00-05:00","core_start":"2026-11-27T09:30:00-05:00","core_end":"2026-11-27T13:00:00-05:00","post_end":"2026-11-27T17:00:00-05:00"},
			{"date":"2026-11-30","core_start":"2026-11-30T14:30:00Z","core_end":"2026-11-30T21:00:00Z"}
		]}`))
	})
	ny, _ := time.LoadLocation("America/New_York")

	days, err := c.Calendar(context.Background(),
		time.Date(2026, 11, 1, 0, 0, 0, 0, ny), time.Date(2026, 11, 30, 0, 0, 0, 0, ny))

	if err != nil || len(days) != 3 {
		t.Fatalf("days = %+v, err = %v", days, err)
	}
	if d := days[0]; d.Date != "2026-11-25" || !d.PreStart.Equal(time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)) ||
		!d.PostEnd.Equal(time.Date(2026, 11, 26, 1, 0, 0, 0, time.UTC)) {
		t.Errorf("day 0 = %+v", d)
	}
	// Early close, written with an offset: after-hours ends 17:00 New York = 22:00 UTC.
	if d := days[1]; !d.PostEnd.Equal(time.Date(2026, 11, 27, 22, 0, 0, 0, time.UTC)) || !d.CoreEnd.Equal(time.Date(2026, 11, 27, 18, 0, 0, 0, time.UTC)) {
		t.Errorf("day 1 = %+v", d)
	}
	if d := days[2]; d.PreStart != nil || d.PostEnd != nil || d.CoreStart == nil || d.CoreEnd == nil {
		t.Errorf("day 2 = %+v, want nil pre/post and set core", d)
	}
}
