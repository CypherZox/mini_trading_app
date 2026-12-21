package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

// minSigningKeyBytes is the shortest HS256 key we accept: the length of the hash it signs with.
const minSigningKeyBytes = 32

type Config struct {
	Addr     string
	LogLevel string

	GuestRatePerMinute int
	GuestRateBurst     int
	TrustedProxies     []netip.Prefix

	// Alpaca credentials never leave the backend.
	AlpacaAPIKey    string
	AlpacaSecretKey string
	AlpacaDataURL   string
	// AlpacaTradingURL hosts assets and the market calendar (paper or live).
	AlpacaTradingURL string
	// AlpacaStreamURL is the market data WebSocket (IEX feed).
	AlpacaStreamURL string
	// QuoteBackfillInterval is how often symbols without a price are filled from snapshots.
	QuoteBackfillInterval time.Duration
	// AllowedOrigins are extra browser origins (host patterns) allowed to call the REST API and open /v1/stream.
	AllowedOrigins []string

	DatabaseURL string

	// JWTSigningKey signs access tokens. Never log it.
	JWTSigningKey   []byte
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration

	// Per-IP limit shared by POST /v1/auth/refresh and /v1/auth/logout.
	RefreshRatePerMinute int
	RefreshRateBurst     int
}

// Load reads the environment and reports every invalid value at once.
func Load() (Config, error) {
	perMinute, err1 := positiveInt("GUEST_RATE_PER_MINUTE", 10)
	burst, err2 := positiveInt("GUEST_RATE_BURST", 10)
	proxies, err3 := prefixes("TRUSTED_PROXIES")
	alpacaKey, err4 := required("ALPACA_API_KEY")
	alpacaSecret, err5 := required("ALPACA_SECRET_KEY")
	databaseURL, err6 := required("DATABASE_URL")
	signingKey, err7 := signingKey("JWT_SIGNING_KEY")
	accessTTL, err8 := duration("ACCESS_TOKEN_TTL", 15*time.Minute)
	refreshTTL, err9 := duration("REFRESH_TOKEN_TTL", 720*time.Hour)
	refreshPerMinute, err10 := positiveInt("REFRESH_RATE_PER_MINUTE", 30)
	refreshBurst, err11 := positiveInt("REFRESH_RATE_BURST", 10)
	backfill, err12 := duration("QUOTE_BACKFILL_INTERVAL", 2*time.Second)
	var errTTL error
	if err8 == nil && err9 == nil && refreshTTL <= accessTTL {
		errTTL = errors.New("REFRESH_TOKEN_TTL must be longer than ACCESS_TOKEN_TTL")
	}
	if err := errors.Join(err1, err2, err3, err4, err5, err6, err7, err8, err9, err10, err11, err12, errTTL); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	return Config{
		Addr:               ":" + str("PORT", "8080"),
		LogLevel:           str("LOG_LEVEL", "info"),
		GuestRatePerMinute: perMinute,
		GuestRateBurst:     burst,
		TrustedProxies:     proxies,
		AlpacaAPIKey:       alpacaKey,
		AlpacaSecretKey:    alpacaSecret,
		AlpacaDataURL:      str("ALPACA_DATA_URL", "https://data.alpaca.markets"),
		AlpacaTradingURL:   str("ALPACA_TRADING_URL", "https://paper-api.alpaca.markets"),
		AlpacaStreamURL:    str("ALPACA_STREAM_URL", "wss://stream.data.alpaca.markets/v2/iex"),

		QuoteBackfillInterval: backfill,
		AllowedOrigins:        list("ALLOWED_ORIGINS"),

		DatabaseURL:          databaseURL,
		JWTSigningKey:        signingKey,
		AccessTokenTTL:       accessTTL,
		RefreshTokenTTL:      refreshTTL,
		RefreshRatePerMinute: refreshPerMinute,
		RefreshRateBurst:     refreshBurst,
	}, nil
}

func str(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// required reports a missing variable by name only, so a secret's value never reaches a log.
func required(key string) (string, error) {
	v := os.Getenv(key)
	if v == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return v, nil
}

// signingKey decodes a standard base64 key and checks its length. Errors never include the value.
func signingKey(key string) ([]byte, error) {
	v := os.Getenv(key)
	if v == "" {
		return nil, fmt.Errorf("%s is required", key)
	}
	b, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return nil, fmt.Errorf("%s must be standard base64", key)
	}
	if len(b) < minSigningKeyBytes {
		return nil, fmt.Errorf("%s must decode to at least %d bytes, got %d", key, minSigningKeyBytes, len(b))
	}
	return b, nil
}

func duration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 15m, got %q", key, v)
	}
	return d, nil
}

func positiveInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, v)
	}
	return n, nil
}

// list splits a comma-separated variable, trimming spaces and dropping empty entries.
func list(key string) []string {
	var out []string
	for part := range strings.SplitSeq(os.Getenv(key), ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func prefixes(key string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for part := range strings.SplitSeq(os.Getenv(key), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		out = append(out, p)
	}
	return out, nil
}
