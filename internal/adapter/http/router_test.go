package http

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Muli94/MoveYourA-BE/internal/domain/usage"
)

func TestHealthAndReadiness(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		path       string
		dbErr      error
		wantStatus int
		wantBody   string
	}{
		{"healthz", "/healthz", nil, http.StatusOK, `"ok"`},
		{"healthz ignores the database", "/healthz", errDown, http.StatusOK, `"ok"`},
		{"readyz with the database", "/readyz", nil, http.StatusOK, `"ready"`},
		{"readyz without the database", "/readyz", errDown, http.StatusServiceUnavailable, codeNotReady},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, limits{})
			h.db.err = tt.dbErr

			rec := h.do(http.MethodGet, tt.path, "")

			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Fatalf("status %d, body %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestUnknownRouteUsesTheEnvelope(t *testing.T) {
	t.Parallel()

	assertError(t, newHarness(t, limits{}).do(http.MethodGet, "/nope", ""), http.StatusNotFound, codeNotFound)
}

func TestRequestID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		incoming string
		keep     bool
	}{
		{"made when missing", "", false},
		{"kept when sane", "abc-123", true},
		{"replaced when unsafe", "line\nbreak", false},
		{"replaced when too long", strings.Repeat("a", 65), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", http.NoBody)
			if tt.incoming != "" {
				req.Header.Set(requestIDHeader, tt.incoming)
			}
			rec := httptest.NewRecorder()

			newHarness(t, limits{}).handler.ServeHTTP(rec, req)

			got := rec.Header().Get(requestIDHeader)
			if got == "" || (got == tt.incoming) != tt.keep {
				t.Fatalf("X-Request-ID %q for incoming %q", got, tt.incoming)
			}
		})
	}
}

func TestRecovererAnswersWithEnvelope(t *testing.T) {
	t.Parallel()
	handler := recoverer(slog.New(slog.NewTextHandler(io.Discard, nil)), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/walks/loop", http.NoBody))

	assertError(t, rec, http.StatusInternalServerError, codeInternal)
}

func TestUsageDaily(t *testing.T) {
	t.Parallel()

	t.Run("counts what loops recorded", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, limits{})
		h.post(validBody)
		h.post(validBody)

		rec := h.do(http.MethodGet, "/usage/daily?date=2026-12-01", "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body)
		}
		body := decode(t, rec.Body.Bytes()).(map[string]any)
		byOutcome := body["byOutcome"].(map[string]any)
		if body["date"] != "2026-12-01" || body["total"] != 2.0 || byOutcome["served"] != 2.0 || len(byOutcome) != len(usage.Outcomes) {
			t.Fatalf("body %v", body)
		}
	})

	t.Run("without a date it is today on the server's clock", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, limits{})
		h.post(validBody)

		rec := h.do(http.MethodGet, "/usage/daily", "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body)
		}
		body := decode(t, rec.Body.Bytes()).(map[string]any)
		if want := testNow.UTC().Format(time.DateOnly); body["date"] != want || body["total"] != 1.0 {
			t.Fatalf("body %v, want date %s and total 1", body, want)
		}
	})

	tests := []struct {
		name       string
		target     string
		repoErr    error
		wantStatus int
		wantCode   string
	}{
		{"malformed date", "/usage/daily?date=01.12.2026", nil, http.StatusBadRequest, codeBadRequest},
		{"future date", "/usage/daily?date=2026-12-02", nil, http.StatusBadRequest, codeBadRequest},
		{"database down", "/usage/daily?date=2026-12-01", errDown, http.StatusInternalServerError, codeInternal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, limits{})
			h.repo.err = tt.repoErr

			assertError(t, h.do(http.MethodGet, tt.target, ""), tt.wantStatus, tt.wantCode)
		})
	}
}
