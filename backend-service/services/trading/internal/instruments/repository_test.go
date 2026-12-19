package instruments

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/sdk/alpaca"
	"go.uber.org/zap"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fakeAlpaca serves the screener and counts calls. Set status to make it fail.
type fakeAlpaca struct {
	calls  atomic.Int32
	status atomic.Int32
	delay  time.Duration
}

func (f *fakeAlpaca) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	time.Sleep(f.delay) // widens the window for concurrent callers; never used for timing assertions
	if s := f.status.Load(); s != 0 {
		w.WriteHeader(int(s))
		return
	}
	if r.URL.Path != "/v1beta1/screener/stocks/most-actives" ||
		r.URL.Query().Get("by") != "volume" || r.URL.Query().Get("top") != "24" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	_, _ = w.Write([]byte(`{
	  "last_updated": "2026-12-17T21:00:00Z",
	  "most_actives": [
	    { "symbol": "OLB",  "trade_count": 450486,  "volume": 471163510 },
	    { "symbol": "NVDA", "trade_count": 3105952, "volume": 308741430 }
	  ]
	}`))
}

func newTestRepo(t *testing.T, f *fakeAlpaca) (RankingRepository, *fakeClock) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	clock := &fakeClock{now: time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)}
	client := alpaca.NewClient(alpaca.Config{DataURL: srv.URL, APIKey: "k", SecretKey: "s"})
	return newRankingRepository(client, zap.NewNop(), clock.Now), clock
}

func TestRankingRepository_MapsRanking(t *testing.T) {
	repo, _ := newTestRepo(t, &fakeAlpaca{})

	got, err := repo.MostActive(context.Background())
	if err != nil {
		t.Fatalf("MostActive: %v", err)
	}

	if want := time.Date(2026, 12, 17, 21, 0, 0, 0, time.UTC); !got.AsOf.Equal(want) {
		t.Errorf("AsOf = %v, want %v", got.AsOf, want)
	}
	want := []RankEntry{
		{Symbol: "OLB", Volume: 471163510, TradeCount: 450486},
		{Symbol: "NVDA", Volume: 308741430, TradeCount: 3105952},
	}
	if len(got.Entries) != len(want) {
		t.Fatalf("Entries = %+v, want %+v", got.Entries, want)
	}
	for i := range want {
		if got.Entries[i] != want[i] {
			t.Errorf("Entries[%d] = %+v, want %+v", i, got.Entries[i], want[i])
		}
	}
}

func TestRankingRepository_CachesFor60Seconds(t *testing.T) {
	f := &fakeAlpaca{}
	repo, clock := newTestRepo(t, f)
	ctx := context.Background()

	if _, err := repo.MostActive(ctx); err != nil {
		t.Fatal(err)
	}
	clock.Advance(59 * time.Second)
	if _, err := repo.MostActive(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("calls within 60s = %d, want 1", n)
	}

	clock.Advance(1 * time.Second) // 60s since the fetch
	if _, err := repo.MostActive(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.calls.Load(); n != 2 {
		t.Fatalf("calls after 60s = %d, want 2", n)
	}
}

func TestRankingRepository_ConcurrentMissesShareOneCall(t *testing.T) {
	f := &fakeAlpaca{delay: 20 * time.Millisecond}
	repo, _ := newTestRepo(t, f)

	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for range 10 {
		wg.Go(func() {
			if _, err := repo.MostActive(context.Background()); err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("MostActive: %v", err)
	}
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("upstream calls = %d, want 1", n)
	}
}

func TestRankingRepository_FailureServesStaleCache(t *testing.T) {
	f := &fakeAlpaca{}
	repo, clock := newTestRepo(t, f)
	ctx := context.Background()

	first, err := repo.MostActive(ctx)
	if err != nil {
		t.Fatal(err)
	}

	f.status.Store(http.StatusInternalServerError)
	clock.Advance(24 * time.Hour) // however old the cache is

	got, err := repo.MostActive(ctx)
	if err != nil {
		t.Fatalf("MostActive with a cached ranking: %v, want no error", err)
	}
	if !got.AsOf.Equal(first.AsOf) || len(got.Entries) != len(first.Entries) {
		t.Errorf("got %+v, want the cached ranking %+v", got, first)
	}
	if n := f.calls.Load(); n != 2 {
		t.Errorf("upstream calls = %d, want 2 (the refresh is still tried)", n)
	}
}

func TestRankingRepository_FailureWithoutCacheReturnsError(t *testing.T) {
	f := &fakeAlpaca{}
	f.status.Store(http.StatusInternalServerError)
	repo, _ := newTestRepo(t, f)

	if _, err := repo.MostActive(context.Background()); err == nil {
		t.Fatal("MostActive with no cache and a failing upstream: err = nil, want an error")
	}
}
