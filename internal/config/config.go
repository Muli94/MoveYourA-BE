// Package config reads the server configuration from the environment and validates it at startup.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// PublicORSBaseURL is the hosted openrouteservice API, which requires a key.
// api.openrouteservice.org answers 410 since 2026-11-24.
const PublicORSBaseURL = "https://api.heigit.org/openrouteservice"

// LogFormat selects the slog handler.
type LogFormat string

// Log formats: JSON for deployed servers, text for a terminal.
const (
	LogFormatJSON LogFormat = "json"
	LogFormatText LogFormat = "text"
)

// AuthMode selects how callers sign in.
type AuthMode string

// Sign-in modes. The provider (the app's D1) is not chosen yet; docs/adr/0003-profile-and-ranking.md.
const (
	// AuthModeNone signs nobody in: /me/profile and POST /walks answer 401, the ranking is anonymous.
	AuthModeNone AuthMode = "none"
	// AuthModeDev trusts "dev:<uuid>[:pro]" tokens. Never on a server reachable from the internet.
	AuthModeDev AuthMode = "dev"
)

// Config is every setting the server reads. Load is the only way to build a valid one.
type Config struct {
	Port            int
	LogFormat       LogFormat
	LogLevel        slog.Level
	ShutdownTimeout time.Duration

	DatabaseURL      string
	DatabaseMaxConns int

	ORSBaseURL      string
	ORSAPIKey       string
	ORSTimeout      time.Duration
	RoundTripPoints int

	MinDistanceMeters int
	MaxDistanceMeters int

	UpstreamPerMinute int
	UpstreamPerDay    int
	BreakerCooldown   time.Duration
	ClientPerMinute   int

	AuthMode         AuthMode
	WalksPerMinute   int
	RankingPerMinute int
}

// Load reads the configuration and reports every invalid value at once, so a bad deploy fails on the first start.
func Load(getenv func(string) string) (Config, error) {
	var errs []error
	c := Config{
		Port:             intInRange(getenv, "PORT", 8080, 1, 65535, &errs),
		LogFormat:        logFormat(getenv, &errs),
		LogLevel:         logLevel(getenv, &errs),
		ShutdownTimeout:  positiveDuration(getenv, "SHUTDOWN_TIMEOUT", 15*time.Second, &errs),
		DatabaseURL:      getenv("DATABASE_URL"),
		DatabaseMaxConns: intInRange(getenv, "DATABASE_MAX_CONNS", 10, 1, 1000, &errs),
		ORSBaseURL:       stringOr(getenv, "ORS_BASE_URL", PublicORSBaseURL),
		ORSAPIKey:        getenv("ORS_API_KEY"),
		ORSTimeout:       positiveDuration(getenv, "ORS_TIMEOUT", 12*time.Second, &errs),
		RoundTripPoints:  intInRange(getenv, "ROUND_TRIP_POINTS", 3, 1, 30, &errs),
		// The hosted API caps round trips at 100 km.
		MinDistanceMeters: intInRange(getenv, "MIN_DISTANCE_METERS", 1000, 1, 100_000, &errs),
		MaxDistanceMeters: intInRange(getenv, "MAX_DISTANCE_METERS", 100_000, 1, 100_000, &errs),
		// Half of the hosted Standard plan as documented in 2026-09 (40/min, 2000/day), so losing the counters on a
		// restart cannot exceed it. HeiGIT changed its quota structure since; check account.heigit.org/info/plans.
		UpstreamPerMinute: intInRange(getenv, "UPSTREAM_PER_MINUTE", 30, 1, 100_000, &errs),
		UpstreamPerDay:    intInRange(getenv, "UPSTREAM_PER_DAY", 900, 1, 10_000_000, &errs),
		BreakerCooldown:   positiveDuration(getenv, "BREAKER_COOLDOWN", time.Hour, &errs),
		ClientPerMinute:   intInRange(getenv, "CLIENT_PER_MINUTE", 20, 1, 100_000, &errs),
		AuthMode:          authMode(getenv, &errs),
		WalksPerMinute:    intInRange(getenv, "WALKS_PER_MINUTE", 10, 1, 100_000, &errs),
		RankingPerMinute:  intInRange(getenv, "RANKING_PER_MINUTE", 30, 1, 100_000, &errs),
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if c.ORSAPIKey == "" && c.ORSBaseURL == PublicORSBaseURL {
		errs = append(errs, errors.New("ORS_API_KEY is required for the hosted openrouteservice API"))
	}
	if c.MinDistanceMeters > c.MaxDistanceMeters {
		errs = append(errs, errors.New("MIN_DISTANCE_METERS must not exceed MAX_DISTANCE_METERS"))
	}
	return c, errors.Join(errs...)
}

// RequestTimeout bounds one HTTP request: the routing call plus time to record and answer.
func (c Config) RequestTimeout() time.Duration {
	return c.ORSTimeout + 5*time.Second
}

func stringOr(getenv func(string) string, key, fallback string) string {
	if v := getenv(key); v != "" {
		return v
	}
	return fallback
}

func intInRange(getenv func(string) string, key string, fallback, lo, hi int, errs *[]error) int {
	v := getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		*errs = append(*errs, fmt.Errorf("%s must be an integer in [%d, %d], got %q", key, lo, hi, v))
		return fallback
	}
	return n
}

func positiveDuration(getenv func(string) string, key string, fallback time.Duration, errs *[]error) time.Duration {
	v := getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		*errs = append(*errs, fmt.Errorf("%s must be a positive duration such as 12s, got %q", key, v))
		return fallback
	}
	return d
}

func logFormat(getenv func(string) string, errs *[]error) LogFormat {
	switch f := LogFormat(stringOr(getenv, "LOG_FORMAT", string(LogFormatJSON))); f {
	case LogFormatJSON, LogFormatText:
		return f
	default:
		*errs = append(*errs, fmt.Errorf("LOG_FORMAT must be json or text, got %q", f))
		return LogFormatJSON
	}
}

func authMode(getenv func(string) string, errs *[]error) AuthMode {
	switch m := AuthMode(stringOr(getenv, "AUTH_MODE", string(AuthModeNone))); m {
	case AuthModeNone, AuthModeDev:
		return m
	default:
		*errs = append(*errs, fmt.Errorf("AUTH_MODE must be none or dev, got %q", m))
		return AuthModeNone
	}
}

func logLevel(getenv func(string) string, errs *[]error) slog.Level {
	var level slog.Level
	v := stringOr(getenv, "LOG_LEVEL", "info")
	if err := level.UnmarshalText([]byte(strings.ToUpper(v))); err != nil {
		*errs = append(*errs, fmt.Errorf("LOG_LEVEL must be debug, info, warn or error, got %q", v))
		return slog.LevelInfo
	}
	return level
}
