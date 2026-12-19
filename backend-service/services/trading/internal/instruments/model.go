package instruments

import "time"

// Section says which part of the home list an item belongs to.
type Section string

const (
	SectionWatchlist  Section = "watchlist"
	SectionMostActive Section = "most_active"
)

// WarningMostActiveUnavailable means the ranking couldn't be loaded, so the list holds the watchlist only.
const WarningMostActiveUnavailable = "most_active_unavailable"

// MostActive is a symbol's place in the day's ranking.
type MostActive struct {
	Rank       int // 1-based
	Volume     int64
	TradeCount int64
}

// RankEntry is one ranked symbol. Its rank is its index in Ranking.Entries + 1.
type RankEntry struct {
	Symbol     string
	Volume     int64
	TradeCount int64
}

// Ranking is the screener's result, in rank order.
type Ranking struct {
	AsOf    time.Time
	Entries []RankEntry
}

type Item struct {
	Symbol     string
	Section    Section
	MostActive *MostActive // nil when the symbol isn't in the ranking
}

// List is the home list: at most HomeListSize items, no duplicate symbols.
type List struct {
	Items          []Item
	MostActiveAsOf *time.Time // nil when the ranking wasn't used
	Warnings       []string
}

// HomeListSize is the most items the home list holds, and the most a watchlist may hold.
const HomeListSize = 24
