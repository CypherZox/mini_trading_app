package instruments

import (
	"fmt"
	"testing"
	"time"
)

var asOf = time.Date(2026, 12, 17, 21, 0, 0, 0, time.UTC)

// ranking builds a Ranking whose entry i has volume 1000-i and trade count 100-i.
func ranking(symbols ...string) Ranking {
	r := Ranking{AsOf: asOf}
	for i, s := range symbols {
		r.Entries = append(r.Entries, RankEntry{Symbol: s, Volume: int64(1000 - i), TradeCount: int64(100 - i)})
	}
	return r
}

func syms(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%02d", prefix, i+1)
	}
	return out
}

func TestMerge(t *testing.T) {
	ranked24 := ranking(syms("R", 24)...) // R01..R24, rank 1..24

	tests := []struct {
		name      string
		watchlist []string
		ranking   Ranking
		want      []string // symbols in order
		sections  []Section
	}{
		{
			name:      "empty watchlist takes the whole ranking",
			watchlist: nil,
			ranking:   ranked24,
			want:      syms("R", 24),
		},
		{
			name:      "five watchlist symbols then nineteen ranked",
			watchlist: []string{"W5", "W4", "W3", "W2", "W1"},
			ranking:   ranked24,
			want:      append([]string{"W5", "W4", "W3", "W2", "W1"}, syms("R", 19)...),
		},
		{
			name:      "full watchlist leaves no room",
			watchlist: syms("W", 24),
			ranking:   ranked24,
			want:      syms("W", 24),
		},
		{
			name:      "partial overlap is skipped in the ranked part",
			watchlist: []string{"W1", "R03", "W2"},
			ranking:   ranked24,
			want: append([]string{"W1", "R03", "W2", "R01", "R02"},
				"R04", "R05", "R06", "R07", "R08", "R09", "R10", "R11", "R12",
				"R13", "R14", "R15", "R16", "R17", "R18", "R19", "R20", "R21", "R22"),
		},
		{
			name:      "full overlap still fills to the end of the ranking",
			watchlist: []string{"R02", "R01"},
			ranking:   ranking("R01", "R02", "R03"),
			want:      []string{"R02", "R01", "R03"},
		},
		{
			name:      "ranking shorter than the room left",
			watchlist: []string{"W1"},
			ranking:   ranking("R01", "R02"),
			want:      []string{"W1", "R01", "R02"},
		},
		{
			name:      "empty ranking gives the watchlist only",
			watchlist: []string{"W1", "W2"},
			ranking:   Ranking{AsOf: asOf},
			want:      []string{"W1", "W2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := merge(tt.watchlist, tt.ranking, 24)

			if len(got.Items) > 24 {
				t.Fatalf("len = %d, want at most 24", len(got.Items))
			}
			seen := map[string]bool{}
			var symbols []string
			for _, it := range got.Items {
				if seen[it.Symbol] {
					t.Fatalf("duplicate symbol %s", it.Symbol)
				}
				seen[it.Symbol] = true
				symbols = append(symbols, it.Symbol)
			}
			if fmt.Sprint(symbols) != fmt.Sprint(tt.want) {
				t.Fatalf("symbols =\n %v\nwant\n %v", symbols, tt.want)
			}

			inWatchlist := map[string]bool{}
			for _, s := range tt.watchlist {
				inWatchlist[s] = true
			}
			for _, it := range got.Items {
				want := SectionMostActive
				if inWatchlist[it.Symbol] {
					want = SectionWatchlist
				}
				if it.Section != want {
					t.Errorf("%s: section = %s, want %s", it.Symbol, it.Section, want)
				}
				if it.Section == SectionMostActive && it.MostActive == nil {
					t.Errorf("%s: most-active item has no ranking stats", it.Symbol)
				}
			}

			if got.MostActiveAsOf == nil || !got.MostActiveAsOf.Equal(asOf) {
				t.Errorf("MostActiveAsOf = %v, want %v", got.MostActiveAsOf, asOf)
			}
		})
	}
}

func TestMerge_AttachesRankingStats(t *testing.T) {
	got := merge([]string{"TSLA", "NVDA"}, ranking("OLB", "AAPL", "NVDA"), 24)

	bySymbol := map[string]Item{}
	for _, it := range got.Items {
		bySymbol[it.Symbol] = it
	}

	if ma := bySymbol["TSLA"].MostActive; ma != nil {
		t.Errorf("TSLA is not ranked, MostActive = %+v, want nil", ma)
	}
	nvda := bySymbol["NVDA"]
	if nvda.Section != SectionWatchlist {
		t.Errorf("NVDA section = %s, want watchlist", nvda.Section)
	}
	if nvda.MostActive == nil || *nvda.MostActive != (MostActive{Rank: 3, Volume: 998, TradeCount: 98}) {
		t.Errorf("NVDA MostActive = %+v, want rank 3, volume 998, trades 98", nvda.MostActive)
	}
	if olb := bySymbol["OLB"].MostActive; olb == nil || olb.Rank != 1 {
		t.Errorf("OLB MostActive = %+v, want rank 1", olb)
	}
}
