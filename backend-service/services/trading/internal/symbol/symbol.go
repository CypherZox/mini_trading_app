// Package symbol holds the instrument symbol format shared by the watchlist and price history.
// It checks the format only; whether a symbol exists, and what kind it is, comes from Alpaca.
package symbol

import (
	"errors"
	"regexp"
	"strings"
)

// ErrInvalid: not 1–15 letters, digits, "." or "-", or only dots.
var ErrInvalid = errors.New("invalid symbol")

// pattern is checked on the raw input, before upper-casing, so non-ASCII letters are refused
// instead of being changed by Unicode case rules.
var pattern = regexp.MustCompile(`^[A-Za-z0-9.-]{1,15}$`)

// Normalize checks a symbol's format and returns it upper-case.
func Normalize(s string) (string, error) {
	if !pattern.MatchString(s) || strings.Trim(s, ".") == "" {
		return "", ErrInvalid
	}
	return strings.ToUpper(s), nil
}
