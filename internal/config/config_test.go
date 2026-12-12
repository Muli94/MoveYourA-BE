package config

import (
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func required(extra map[string]string) map[string]string {
	values := map[string]string{"ORS_API_KEY": "key", "DATABASE_URL": "postgres://localhost/db"}
	maps.Copy(values, extra)
	return values
}

func TestLoadDefaults(t *testing.T) {
	t.Parallel()

	c, err := Load(env(required(nil)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := Config{
		Port:              8080,
		LogFormat:         LogFormatJSON,
		LogLevel:          slog.LevelInfo,
		ShutdownTimeout:   15 * time.Second,
		DatabaseURL:       "postgres://localhost/db",
		DatabaseMaxConns:  10,
		ORSBaseURL:        PublicORSBaseURL,
		ORSAPIKey:         "key",
		ORSTimeout:        12 * time.Second,
		RoundTripPoints:   3,
		MinDistanceMeters: 1000,
		MaxDistanceMeters: 100_000,
		UpstreamPerMinute: 30,
		UpstreamPerDay:    900,
		BreakerCooldown:   time.Hour,
		ClientPerMinute:   20,
		AuthMode:          AuthModeNone,
		WalksPerMinute:    10,
		RankingPerMinute:  30,
	}
	if c != want {
		t.Fatalf("got %+v, want %+v", c, want)
	}
}

func TestLoadAccepts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		env   map[string]string
		check func(Config) bool
	}{
		{
			"self-hosted without key",
			map[string]string{"DATABASE_URL": "postgres://x", "ORS_BASE_URL": "http://localhost:8082/ors"},
			func(c Config) bool { return c.ORSAPIKey == "" },
		},
		{
			"text logs at debug",
			required(map[string]string{"LOG_FORMAT": "text", "LOG_LEVEL": "debug"}),
			func(c Config) bool { return c.LogFormat == LogFormatText && c.LogLevel == slog.LevelDebug },
		},
		{
			"custom port",
			required(map[string]string{"PORT": "9090"}),
			func(c Config) bool { return c.Port == 9090 },
		},
		{
			"development sign-in",
			required(map[string]string{"AUTH_MODE": "dev", "WALKS_PER_MINUTE": "5", "RANKING_PER_MINUTE": "60"}),
			func(c Config) bool {
				return c.AuthMode == AuthModeDev && c.WalksPerMinute == 5 && c.RankingPerMinute == 60
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, err := Load(env(tt.env))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.check(c) {
				t.Fatalf("unexpected config %+v", c)
			}
		})
	}
}

func TestLoadRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"nothing set", nil, []string{"ORS_API_KEY", "DATABASE_URL"}},
		{"every invalid value at once", required(map[string]string{
			"UPSTREAM_PER_MINUTE": "zero",
			"ORS_TIMEOUT":         "-1s",
			"MIN_DISTANCE_METERS": "90000",
			"MAX_DISTANCE_METERS": "5000",
			"PORT":                "70000",
			"LOG_FORMAT":          "xml",
			"LOG_LEVEL":           "loud",
			"AUTH_MODE":           "firebase",
			"WALKS_PER_MINUTE":    "0",
		}), []string{"UPSTREAM_PER_MINUTE", "ORS_TIMEOUT", "MIN_DISTANCE_METERS must not exceed", "PORT", "LOG_FORMAT", "LOG_LEVEL", "AUTH_MODE", "WALKS_PER_MINUTE"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Load(env(tt.env))
			if err == nil {
				t.Fatal("want an error")
			}
			for _, key := range tt.want {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("error %q does not mention %s", err, key)
				}
			}
		})
	}
}
