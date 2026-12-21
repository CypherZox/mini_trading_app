// Package prices streams live US stock prices to signed-in clients over /v1/stream
// (feature 001). One Alpaca stream connection is shared by every client: a symbol is
// subscribed upstream while at least one client wants it.
package prices

import "time"

// Basis says whether a price is the last trade or, before the first trade, the quote midpoint.
type Basis string

const (
	BasisTrade Basis = "trade"
	BasisQuote Basis = "quote"
)

// Source says where a price came from: the stream, or the snapshots backfill.
type Source string

const (
	SourceWS  Source = "ws"
	SourceAPI Source = "api"
)

// Status is the upstream state clients are told about.
type Status string

const (
	StatusLive         Status = "live"
	StatusReconnecting Status = "reconnecting"
	StatusUnavailable  Status = "unavailable"
)

// Trade is one trade for a symbol.
type Trade struct {
	Symbol string
	Price  float64
	Time   time.Time
	Source Source
}

// QuoteTick is one top-of-book quote. A side of 0 has no active order.
type QuoteTick struct {
	Symbol string
	Bid    float64
	Ask    float64
	Time   time.Time
	Source Source
}

// Snapshot is one symbol from the snapshots call. Each part can be missing.
type Snapshot struct {
	Trade         *Trade
	Quote         *QuoteTick
	PreviousClose *float64
}

// Quote is what clients receive for a symbol.
type Quote struct {
	Symbol        string
	Price         float64
	Basis         Basis
	Bid           *float64
	Ask           *float64
	PreviousClose *float64
	AsOf          time.Time // of the trade or quote behind Price
	Source        Source
}

// RejectReason says why the upstream refused symbols.
type RejectReason int

const (
	// RejectInvalid: the upstream won't stream the symbols; they become unavailable.
	RejectInvalid RejectReason = iota + 1
	// RejectLimit: the account's symbol limit; the clients that asked get symbol_limit.
	RejectLimit
)

// Rejection is the upstream refusing one subscribe request's symbols on one channel group.
type Rejection struct {
	Symbols []string
	Reason  RejectReason
	Channel Channel // zero: prices, as before feature 006
}

// Channel is a channel group a client subscribes to (feature 006, data-model.md Channel).
type Channel int

const (
	// ChannelPrices is trades upstream; the default when a client names none.
	ChannelPrices Channel = iota
	// ChannelBars is bars, updatedBars and dailyBars upstream.
	ChannelBars
	// ChannelQuotes is quotes upstream: live bid and ask (owner decision 2026-12-20).
	ChannelQuotes
)

// String is the client spelling.
func (c Channel) String() string {
	switch c {
	case ChannelBars:
		return "bars"
	case ChannelQuotes:
		return "quotes"
	}
	return "prices"
}

// BarKind is a candle's interval: one minute, or the trading day so far.
type BarKind string

const (
	BarMinute BarKind = "minute"
	BarDaily  BarKind = "daily"
)

// Bar is one candle as the provider built it (data-model.md Bar). Values are never changed.
type Bar struct {
	Symbol     string
	Kind       BarKind
	Time       time.Time // minute start, or New York midnight of the trading day
	Open       float64
	High       float64
	Low        float64
	Close      float64
	Volume     int64
	TradeCount int64
	VWAP       float64
	Revised    bool // a correction of a minute after late trades
}
