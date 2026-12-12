package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/Muli94/moveyoura-api/internal/config"
	"github.com/Muli94/moveyoura-api/internal/platform/requestid"
)

func TestNewAddsRequestIDFromContext(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	log := New(&buf, config.LogFormatJSON, slog.LevelInfo).With("component", "test")

	log.InfoContext(requestid.With(context.Background(), "abc"), "hello")
	log.DebugContext(context.Background(), "below the level")

	var record map[string]any
	if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
		t.Fatalf("want exactly one JSON record, got %q: %v", buf.String(), err)
	}
	if record["request_id"] != "abc" || record["component"] != "test" || record["msg"] != "hello" {
		t.Fatalf("record %v", record)
	}
}
