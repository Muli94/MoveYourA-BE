package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
)

const (
	walkRequestPath     = "../../../contract/walk-request.json"
	walkGoldenPath      = "../../../contract/walk-response.json"
	profileGoldenPath   = "../../../contract/profile-response.json"
	rankingGoldenPath   = "../../../contract/ranking-response.json"
	walkerID            = "6f1c0b8e-2f0a-4c2e-9a51-6f0e3d7b1a2c"
	proToken            = "dev:" + walkerID + ":pro"
	freeToken           = "dev:" + walkerID
	walkBodyWithoutTime = `"timeZone":"Europe/Warsaw","distanceMeters":4080,"durationSeconds":3060,"outcome":"completed","requestedDistanceMeters":4000,"routeDistanceMeters":4120`
)

var december = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// walkBody is a plausible walk that started at start (UTC, 15:04 style) with its own client ID.
func walkBody(clientID, startedAt, endedAt string) string {
	return `{"clientWalkId":"` + clientID + `","startedAt":"` + startedAt + `","endedAt":"` + endedAt + `",` + walkBodyWithoutTime + `}`
}

// seedOthers puts three Pro walkers and one without Pro into December.
func seedOthers(h *harness) {
	pro := testNow.AddDate(0, 1, 0)
	for i, w := range []struct {
		name   string
		meters int
		pro    bool
	}{{"Marta Wiśniewska", 11_720, true}, {"Kuba Nowak", 4080, true}, {"Ola Zielińska", 2500, true}, {"Bez Pro", 30_000, false}} {
		var id uuid.UUID
		id[0], id[15] = 0xaa, byte(i+1)
		u := account.User{ID: id, DisplayName: w.name, CreatedAt: testNow, WeeklyGoalMeters: account.DefaultWeeklyGoalMeters}
		if w.pro {
			u.ProUntil = &pro
		}
		h.store.setTotal(u, december, w.meters)
	}
}

func assertGolden(t *testing.T, path string, rec *httptest.ResponseRecorder) {
	t.Helper()
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, bytes.TrimSpace(rec.Body.Bytes()), "", "  "); err != nil {
		t.Fatalf("invalid JSON %s", rec.Body)
	}
	pretty.WriteByte('\n')
	if *update {
		if err := os.WriteFile(path, pretty.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want := readFile(t, path); !bytes.Equal(pretty.Bytes(), want) {
		t.Fatalf("the answer drifted from %s (run make contract after an intended change):\n%s", path, pretty.Bytes())
	}
}

func field(t *testing.T, rec *httptest.ResponseRecorder, path ...string) any {
	t.Helper()
	v := decode(t, rec.Body.Bytes())
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("no %v in %s", path, rec.Body)
		}
		v = m[p]
	}
	return v
}

func TestWalkMatchesContract(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	h.token = proToken

	rec := h.do(http.MethodPost, "/walks", string(readFile(t, walkRequestPath)))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	assertGolden(t, walkGoldenPath, rec)
}

func TestWalkUploadIsIdempotent(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	h.token = proToken
	body := string(readFile(t, walkRequestPath))

	first := h.do(http.MethodPost, "/walks", body)
	second := h.do(http.MethodPost, "/walks", body)

	if first.Code != http.StatusCreated || second.Code != http.StatusOK || first.Body.String() != second.Body.String() {
		t.Fatalf("first %d %s, second %d %s", first.Code, first.Body, second.Code, second.Body)
	}
	profile := h.do(http.MethodGet, "/me/profile", "")
	if got := field(t, profile, "allTime", "walkCount"); got != 1.0 {
		t.Fatalf("walk count %v after a repeated upload", got)
	}
}

func TestWalkNeedsASignedInUser(t *testing.T) {
	t.Parallel()

	for _, token := range []string{"", "dev:not-a-uuid", "Basic abc"} {
		h := newHarness(t, limits{})
		h.token = token
		assertError(t, h.do(http.MethodPost, "/walks", string(readFile(t, walkRequestPath))), http.StatusUnauthorized, codeUnauthorized)
	}
}

func TestWalkRejectsInvalidBodies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		body      string
		status    int
		code      string
		badFields []string
	}{
		{"not JSON", `{`, http.StatusBadRequest, codeBadRequest, nil},
		{"empty object", `{}`, http.StatusUnprocessableEntity, codeInvalidWalk, []string{
			"clientWalkId", "startedAt", "endedAt", "timeZone", "distanceMeters", "durationSeconds", "outcome", "requestedDistanceMeters", "routeDistanceMeters",
		}},
		{
			"fractional metres", strings.Replace(walkBody(walkerID, "2026-12-01T10:00:00Z", "2026-12-01T10:51:00Z"), "4080", "4080.5", 1),
			http.StatusUnprocessableEntity, codeInvalidWalk,
			[]string{"distanceMeters"},
		},
		{
			"timestamp without a zone", walkBody(walkerID, "2026-12-01T10:00:00", "2026-12-01T10:51:00Z"),
			http.StatusUnprocessableEntity, codeInvalidWalk,
			[]string{"startedAt"},
		},
		{
			"bad client id and zone", strings.Replace(walkBody("abc", "2026-12-01T10:00:00Z", "2026-12-01T10:51:00Z"), "Europe/Warsaw", "CET+1", 1),
			http.StatusUnprocessableEntity, codeInvalidWalk,
			[]string{"clientWalkId", "timeZone"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, limits{})
			h.token = proToken

			rec := h.do(http.MethodPost, "/walks", tt.body)

			assertError(t, rec, tt.status, tt.code)
			var body errorBody
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if len(body.Fields) != len(tt.badFields) {
				t.Fatalf("fields %v, want %v", body.Fields, tt.badFields)
			}
			for _, f := range tt.badFields {
				if body.Fields[f] == "" {
					t.Fatalf("no error for %s in %v", f, body.Fields)
				}
			}
		})
	}
}

func TestWalkFlaggedIsStoredButAddsNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	h.token = proToken
	_ = h.do(http.MethodPost, "/walks", walkBody(walkerID, "2026-12-01T10:00:00Z", "2026-12-01T10:10:00Z"))
	rec := h.do(http.MethodPost, "/walks", strings.Replace(walkBody(walkerID, "2026-12-01T10:00:00Z", "2026-12-01T10:10:00Z"), "3060", "600", 1))

	if rec.Code != http.StatusOK || field(t, rec, "status") != "counted" {
		t.Fatalf("a repeat with other values must return the stored walk: %d %s", rec.Code, rec.Body)
	}
	// 4 km in 10 minutes is 24 km/h.
	other := walkBody("11111111-2f0a-4c2e-9a51-6f0e3d7b1a2c", "2026-12-01T11:00:00Z", "2026-12-01T11:10:00Z")
	rec = h.do(http.MethodPost, "/walks", strings.Replace(other, "3060", "600", 1))

	if rec.Code != http.StatusCreated || field(t, rec, "status") != "flagged" || field(t, rec, "monthDistanceAddedMeters") != 0.0 {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
}

func TestWalkPerUserLimit(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{walksPerMinute: 1})
	h.token = proToken
	body := string(readFile(t, walkRequestPath))

	_ = h.do(http.MethodPost, "/walks", body)
	rec := h.do(http.MethodPost, "/walks", body)

	assertError(t, rec, http.StatusTooManyRequests, codeRateLimited)
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
}

func TestProfileMatchesContract(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	seedOthers(h)
	h.token, h.zone = proToken, "Europe/Warsaw"
	_ = h.do(http.MethodPost, "/walks", string(readFile(t, walkRequestPath)))
	_ = h.do(http.MethodPost, "/walks", walkBody("22222222-2f0a-4c2e-9a51-6f0e3d7b1a2c", "2026-11-20T09:00:00Z", "2026-11-20T09:51:00Z"))

	rec := h.do(http.MethodGet, "/me/profile", "")

	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("status %d, headers %v, body %s", rec.Code, rec.Header(), rec.Body)
	}
	assertGolden(t, profileGoldenPath, rec)
}

func TestProfileOfANewWalker(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	h.token = freeToken

	rec := h.do(http.MethodGet, "/me/profile", "")

	want := `{"displayName":"Walker 6f1c0b","walkingSince":"2026-12","week":{"distanceMeters":0,"goalMeters":15000,"walkCount":0,"streakWeeks":0},` +
		`"ranking":null,"allTime":{"distanceMeters":0,"walkCount":0,"durationSeconds":0},` +
		`"records":{"longestWalkMeters":null,"longestStreakWeeks":null,"averageWalkMeters":null}}`
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
}

func TestProfileWithoutProIsNotRanked(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	h.token = freeToken
	_ = h.do(http.MethodPost, "/walks", string(readFile(t, walkRequestPath)))

	rec := h.do(http.MethodGet, "/me/profile", "")

	if field(t, rec, "ranking") != nil || field(t, rec, "allTime", "distanceMeters") != 4080.0 {
		t.Fatalf("body %s", rec.Body)
	}
}

func TestProfileErrors(t *testing.T) {
	t.Parallel()

	h := newHarness(t, limits{})
	assertError(t, h.do(http.MethodGet, "/me/profile", ""), http.StatusUnauthorized, codeUnauthorized)

	h.token, h.zone = freeToken, "Mars/Olympus"
	assertError(t, h.do(http.MethodGet, "/me/profile", ""), http.StatusBadRequest, codeBadRequest)
}

func TestRankingMatchesContract(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	seedOthers(h)
	h.token = proToken
	_ = h.do(http.MethodPost, "/walks", string(readFile(t, walkRequestPath)))

	rec := h.do(http.MethodGet, "/rankings/monthly?month=2026-12&limit=2", "")

	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("status %d, headers %v, body %s", rec.Code, rec.Header(), rec.Body)
	}
	assertGolden(t, rankingGoldenPath, rec)
}

func TestRankingViewers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		token       string
		wantViewer  string
		wantCurrent bool
		wantCache   string
	}{
		{"anonymous", "", "anonymous", false, "public, max-age=60"},
		{"an invalid token is anonymous, never 401", "dev:nobody", "anonymous", false, "public, max-age=60"},
		{"signed in without Pro", freeToken, "free", false, "private, no-store"},
		{"Pro member", proToken, "pro", true, "private, no-store"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, limits{})
			seedOthers(h)
			h.token = proToken
			_ = h.do(http.MethodPost, "/walks", string(readFile(t, walkRequestPath)))
			h.token = tt.token

			rec := h.do(http.MethodGet, "/rankings/monthly?month=2026-12", "")

			if rec.Code != http.StatusOK || field(t, rec, "viewer") != tt.wantViewer || rec.Header().Get("Cache-Control") != tt.wantCache {
				t.Fatalf("status %d, cache %q, body %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
			}
			if got := field(t, rec, "currentWalkerEntry") != nil; got != tt.wantCurrent {
				t.Fatalf("current entry %v, want %v", got, tt.wantCurrent)
			}
			// Without Pro the walker is not ranked: three Pro walkers, plus the caller only while Pro.
			wantCount := 3.0
			if tt.wantViewer != "free" {
				wantCount = 4
			}
			if got := field(t, rec, "rankedCount"); got != wantCount {
				t.Fatalf("ranked %v, want %v", got, wantCount)
			}
		})
	}
}

func TestRankingPagesWithACursor(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})
	seedOthers(h)

	first := h.do(http.MethodGet, "/rankings/monthly?month=2026-12&limit=2", "")
	cursor, _ := field(t, first, "nextCursor").(string)
	second := h.do(http.MethodGet, "/rankings/monthly?month=2026-12&limit=2&cursor="+cursor, "")

	entries, _ := field(t, second, "entries").([]any)
	if cursor == "" || len(entries) != 1 || field(t, second, "nextCursor") != nil {
		t.Fatalf("first %s, second %s", first.Body, second.Body)
	}
	if place := entries[0].(map[string]any)["place"]; place != 3.0 {
		t.Fatalf("place %v on the second page", place)
	}
}

func TestRankingDefaultsToTheCallersMonth(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{})

	if got := field(t, h.do(http.MethodGet, "/rankings/monthly", ""), "month"); got != "2026-12" {
		t.Fatalf("month %v", got)
	}
	h.zone = "Mars/Olympus"
	assertError(t, h.do(http.MethodGet, "/rankings/monthly", ""), http.StatusBadRequest, codeBadRequest)
}

func TestRankingRejectsBadQueries(t *testing.T) {
	t.Parallel()

	for _, q := range []string{"month=2026-13", "month=12-2026", "limit=0", "limit=101", "limit=x", "cursor=!", "cursor=bzA"} {
		h := newHarness(t, limits{})
		assertError(t, h.do(http.MethodGet, "/rankings/monthly?"+q, ""), http.StatusBadRequest, codeBadRequest)
	}
}

func TestRankingPerAddressLimit(t *testing.T) {
	t.Parallel()
	h := newHarness(t, limits{rankingPerMinute: 1})

	_ = h.do(http.MethodGet, "/rankings/monthly", "")

	assertError(t, h.do(http.MethodGet, "/rankings/monthly", ""), http.StatusTooManyRequests, codeRateLimited)
}
