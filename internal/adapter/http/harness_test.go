package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Muli94/moveyoura-api/internal/adapter/devauth"
	"github.com/Muli94/moveyoura-api/internal/adapter/ors"
	"github.com/Muli94/moveyoura-api/internal/adapter/quota"
	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/loop"
	"github.com/Muli94/moveyoura-api/internal/domain/profile"
	"github.com/Muli94/moveyoura-api/internal/domain/ranking"
	"github.com/Muli94/moveyoura-api/internal/domain/usage"
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
	"github.com/Muli94/moveyoura-api/internal/platform/ratelimit"
)

const (
	goldenPath  = "../../../contract/loop-response.json"
	requestPath = "../../../contract/loop-request.json"
	orsFixture  = "../ors/testdata/round-trip.geojson"
	validBody   = `{"lat":52.2297,"lon":21.0122,"distanceMeters":5000,"seed":7,"language":"pl"}`
)

var testNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func clock() time.Time { return testNow }

// memoryRepo is an in-memory usage.Repository.
type memoryRepo struct {
	mu       sync.Mutex
	attempts []usage.Attempt
	err      error
}

func (r *memoryRepo) Save(_ context.Context, a usage.Attempt) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.attempts = append(r.attempts, a)
	return r.err
}

func (r *memoryRepo) CountByOutcome(_ context.Context, from, to time.Time) (map[usage.Outcome]int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	counts := map[usage.Outcome]int{}
	for _, a := range r.attempts {
		if !a.At.Before(from) && a.At.Before(to) {
			counts[a.Outcome]++
		}
	}
	return counts, r.err
}

func (r *memoryRepo) outcomes() []usage.Outcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]usage.Outcome, len(r.attempts))
	for i, a := range r.attempts {
		out[i] = a.Outcome
	}
	return out
}

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

type limits struct {
	perMinute, perDay, perClient, walksPerMinute, rankingPerMinute int
}

// harness is the whole server with real services; only openrouteservice and the database are fakes.
type harness struct {
	handler  http.Handler
	repo     *memoryRepo
	calls    atomic.Int32
	lastBody atomic.Value
	respond  func(w http.ResponseWriter, r *http.Request)
	db       pinger
	store    *memoryStore
	token    string
	zone     string
}

func newHarness(t *testing.T, l limits) *harness {
	t.Helper()
	h := &harness{repo: &memoryRepo{}, store: newMemoryStore()}
	h.respond = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(readFile(t, orsFixture)) }
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		h.lastBody.Store(raw)
		h.respond(w, r)
	}))
	t.Cleanup(upstream.Close)

	if l == (limits{}) {
		l = limits{perMinute: 30, perDay: 900, perClient: 20}
	}
	if l.walksPerMinute == 0 {
		l.walksPerMinute = 100
	}
	if l.rankingPerMinute == 0 {
		l.rankingPerMinute = 100
	}
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	usageService := usage.NewService(h.repo, clock)
	provider := quota.NewProvider(
		ors.NewClient(upstream.URL, "test-key", ors.WithTimeout(200*time.Millisecond)),
		ratelimit.NewGovernor(l.perMinute, l.perDay, time.Hour, clock),
	)
	loops := loop.NewService(provider, usageService, loop.Limits{MinDistanceMeters: 1000, MaxDistanceMeters: 100_000}, clock, discard)
	walks := walk.NewService(h.store, h.store, clock)
	rankings := ranking.NewService(h.store, clock)
	h.handler = NewRouter(Deps{
		Loops:          loops,
		Usage:          usageService,
		Walks:          walks,
		Profiles:       profile.NewService(walks, rankings, clock),
		Rankings:       rankings,
		Auth:           devauth.New(account.NewService(h.store, clock), clock),
		Clients:        ratelimit.NewClientLimiter(l.perClient, time.Minute, clock),
		Walkers:        ratelimit.NewClientLimiter(l.walksPerMinute, time.Minute, clock),
		Readers:        ratelimit.NewClientLimiter(l.rankingPerMinute, time.Minute, clock),
		Now:            clock,
		Database:       &h.db,
		Logger:         discard,
		RequestTimeout: 5 * time.Second,
	})
	return h
}

func (h *harness) do(method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if h.token != "" {
		req.Header.Set("Authorization", "Bearer "+h.token)
	}
	if h.zone != "" {
		req.Header.Set(timeZoneHeader, h.zone)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec
}

func (h *harness) post(body string) *httptest.ResponseRecorder {
	return h.do(http.MethodPost, "/walks/loop", body)
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func decode(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("invalid JSON %q: %v", raw, err)
	}
	return v
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d, body %s", rec.Code, status, rec.Body)
	}
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != code || body.Message == "" {
		t.Fatalf("body %s, want code %q with a message", rec.Body, code)
	}
}

var errDown = errors.New("down")
