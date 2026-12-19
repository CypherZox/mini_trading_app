package watchlist

import (
	"errors"
	"time"
)

// MaxItems is the most symbols a watchlist holds (FR-012). It matches the home list's size.
const MaxItems = 24

var (
	// ErrInvalidSymbol: not 1–15 letters, digits, "." or "-".
	ErrInvalidSymbol = errors.New("invalid symbol")
	// ErrWatchlistFull: MaxItems symbols are saved and this one is new.
	ErrWatchlistFull = errors.New("watchlist full")
	// ErrUserNotFound: the token's user has no row, for example after a database reset.
	ErrUserNotFound = errors.New("user not found")
)

// Item is one saved symbol.
type Item struct {
	Symbol  string
	AddedAt time.Time
}
