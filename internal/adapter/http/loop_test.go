package http

import (
	"bytes"
	"encoding/json"
	"flag"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/usage"
)

var update = flag.Bool("update", false, "rewrite the contract/*-response.json files")

func TestLoopMatchesContract(t *testing.T) {
	h := newHarness(t, limits{})

	rec := h.post(string(readFile(t, requestPath)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type %q", ct)
	}
	if *update {
		var pretty bytes.Buffer
		_ = json.Indent(&pretty, rec.Body.Bytes(), "", "  ")
		if err := os.WriteFile(goldenPath, pretty.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := decode(t, rec.Body.Bytes()), decode(t, readFile(t, goldenPath)); !reflect.DeepEqual(got, want) {
		t.Fatalf("response differs from %s\n got %s", goldenPath, rec.Body)
	}

	sent := decode(t, h.lastBody.Load().([]byte)).(map[string]any)
	wantSent := map[string]any{"length": 5000.0, "points": 3.0, "seed": 7.0}
	if got := sent["options"].(map[string]any)["round_trip"]; !reflect.DeepEqual(got, wantSent) {
		t.Fatalf("round_trip sent %v, want %v", got, wantSent)
	}
	if got := sent["coordinates"]; !reflect.DeepEqual(got, []any{[]any{21.0122, 52.2297}}) {
		t.Fatalf("coordinates sent %v, want [[lon, lat]]", got)
	}
	if got := h.repo.outcomes(); !slices.Equal(got, []usage.Outcome{usage.OutcomeServed}) {
		t.Fatalf("recorded %v", got)
	}
}

func TestLoopDefaultsLanguageAndOmitsSeed(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})

	rec := h.post(`{"lat":52.2297,"lon":21.0122,"distanceMeters":5000}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	sent := decode(t, h.lastBody.Load().([]byte)).(map[string]any)
	if sent["language"] != "pl" {
		t.Fatalf("language %v, want pl", sent["language"])
	}
	if _, ok := sent["options"].(map[string]any)["round_trip"].(map[string]any)["seed"]; ok {
		t.Fatal("sent a seed the client did not ask for")
	}
}

func TestLoopRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"not json":            `nope`,
		"array":               `[]`,
		"missing lat":         `{"lon":21,"distanceMeters":5000}`,
		"lat out of range":    `{"lat":91,"lon":21,"distanceMeters":5000}`,
		"lon out of range":    `{"lat":52,"lon":-181,"distanceMeters":5000}`,
		"missing distance":    `{"lat":52,"lon":21}`,
		"fractional distance": `{"lat":52,"lon":21,"distanceMeters":5000.5}`,
		"distance too small":  `{"lat":52,"lon":21,"distanceMeters":999}`,
		"huge negative":       `{"lat":52,"lon":21,"distanceMeters":-1e300}`,
		"negative seed":       `{"lat":52,"lon":21,"distanceMeters":5000,"seed":-1}`,
		"fractional seed":     `{"lat":52,"lon":21,"distanceMeters":5000,"seed":1.5}`,
		"seed too large":      `{"lat":52,"lon":21,"distanceMeters":5000,"seed":2147483648}`,
		"huge seed":           `{"lat":52,"lon":21,"distanceMeters":5000,"seed":1e300}`,
		"unknown language":    `{"lat":52,"lon":21,"distanceMeters":5000,"language":"de"}`,
		"body too large":      `{"lat":52,"lon":21,"distanceMeters":5000,"pad":"` + strings.Repeat("x", maxRequestBytes) + `"}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, limits{})

			assertError(t, h.post(body), http.StatusBadRequest, codeBadRequest)

			if n := h.calls.Load(); n != 0 {
				t.Fatalf("called routing %d times", n)
			}
			if got := h.repo.outcomes(); len(got) != 0 {
				t.Fatalf("recorded an invalid request: %v", got)
			}
		})
	}
}

func TestLoopRejectsTooLargeDistanceWithoutCallingRouting(t *testing.T) {
	t.Parallel()

	for _, distance := range []string{"100001", "1e300"} {
		t.Run(distance, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, limits{})

			assertError(t, h.post(`{"lat":52,"lon":21,"distanceMeters":`+distance+`}`), http.StatusBadRequest, codeDistanceTooLarge)

			if n := h.calls.Load(); n != 0 {
				t.Fatalf("called routing %d times", n)
			}
		})
	}
}

func TestLoopMapsRoutingErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		status      int
		body        string
		wantStatus  int
		wantCode    string
		wantOutcome usage.Outcome
	}{
		{"route not found", 404, `{"error":{"code":2009,"message":"Route could not be found"}}`, 422, codeNoRoute, usage.OutcomeNoRoute},
		{"point not found", 404, `{"error":{"code":2010,"message":"Point was not found"}}`, 422, codeNoRoute, usage.OutcomeNoRoute},
		{"distance over the routing limit", 400, `{"error":{"code":2004,"message":"Parameter value exceeds the maximum allowed limit"}}`, 400, codeDistanceTooLarge, usage.OutcomeDistanceTooLarge},
		{"routing minute limit", 429, `{}`, 429, codeRateLimited, usage.OutcomeRateLimited},
		{"routing internal error", 500, `{"error":{"code":2099,"message":"Unknown internal error"}}`, 502, codeUpstreamUnavailable, usage.OutcomeUpstreamUnavailable},
		{"routing rejects the key", 401, `{"error":"Unauthorized"}`, 502, codeUpstreamUnavailable, usage.OutcomeUpstreamUnavailable},
		{"routing bad gateway", 502, `<html></html>`, 502, codeUpstreamUnavailable, usage.OutcomeUpstreamUnavailable},
		{"routing returns garbage", 200, `{"features":[]}`, 502, codeUpstreamUnavailable, usage.OutcomeUpstreamUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, limits{})
			h.respond = func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}

			assertError(t, h.post(validBody), tt.wantStatus, tt.wantCode)

			if got := h.repo.outcomes(); !slices.Equal(got, []usage.Outcome{tt.wantOutcome}) {
				t.Fatalf("recorded %v, want %s", got, tt.wantOutcome)
			}
		})
	}
}

func TestLoopRoutingMinuteLimitSetsRetryAfter(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	h.respond = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "17")
		w.WriteHeader(http.StatusTooManyRequests)
	}

	rec := h.post(validBody)

	assertError(t, rec, http.StatusTooManyRequests, codeRateLimited)
	if got := rec.Header().Get("Retry-After"); got != "17" {
		t.Fatalf("Retry-After %q, want 17", got)
	}
}

func TestLoopQuotaSpentOpensBreaker(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	h.respond = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"Daily quota reached"}`))
	}

	assertError(t, h.post(validBody), http.StatusServiceUnavailable, codeQuotaExhausted)
	rec := h.post(validBody)

	assertError(t, rec, http.StatusServiceUnavailable, codeQuotaExhausted)
	if got := rec.Header().Get("Retry-After"); got != "3600" {
		t.Fatalf("Retry-After %q, want 3600", got)
	}
	if n := h.calls.Load(); n != 1 {
		t.Fatalf("called routing %d times, want 1", n)
	}
}

func TestLoopRoutingTimeout(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	h.respond = func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}

	assertError(t, h.post(validBody), http.StatusGatewayTimeout, codeUpstreamUnavailable)
}

func TestLoopUpstreamMinuteBudget(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{perMinute: 2, perDay: 900, perClient: 20})

	h.post(validBody)
	h.post(validBody)
	rec := h.post(validBody)

	assertError(t, rec, http.StatusTooManyRequests, codeRateLimited)
	if rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("Retry-After %q, want 60", rec.Header().Get("Retry-After"))
	}
	if n := h.calls.Load(); n != 2 {
		t.Fatalf("called routing %d times, want 2", n)
	}
}

func TestLoopUpstreamDayBudget(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{perMinute: 30, perDay: 1, perClient: 20})

	h.post(validBody)

	assertError(t, h.post(validBody), http.StatusServiceUnavailable, codeQuotaExhausted)
}

func TestLoopPerClientLimit(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{perMinute: 30, perDay: 900, perClient: 1})

	h.post(validBody)

	assertError(t, h.post(validBody), http.StatusTooManyRequests, codeRateLimited)
	if n := h.calls.Load(); n != 1 {
		t.Fatalf("called routing %d times, want 1", n)
	}
}

func TestLoopServedWhenTheLedgerFails(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	h.repo.err = errDown

	if rec := h.post(validBody); rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
}
