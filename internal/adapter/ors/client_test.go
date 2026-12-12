package ors

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/loop"
)

func serve(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

func fixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/round-trip.geojson")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func seed(n int) *int { return &n }

var warsaw = loop.Request{Lat: 52.2297, Lon: 21.0122, DistanceMeters: 5000, Seed: seed(7), Language: loop.LanguagePL}

func TestRoundTripSendsRequestAndParsesRoute(t *testing.T) {
	t.Parallel()

	var gotBody map[string]any
	var gotAuth, gotPath, gotMethod string
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath, gotMethod = r.Header.Get("Authorization"), r.URL.Path, r.Method
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write(fixture(t))
	})

	route, err := NewClient(srv.URL+"/", "secret", WithRoundTripPoints(4)).RoundTrip(context.Background(), warsaw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotMethod != http.MethodPost || gotPath != directionsPath || gotAuth != "secret" {
		t.Fatalf("got %s %s auth %q", gotMethod, gotPath, gotAuth)
	}
	wantBody := map[string]any{
		"coordinates":  []any{[]any{21.0122, 52.2297}},
		"options":      map[string]any{"round_trip": map[string]any{"length": 5000.0, "points": 4.0, "seed": 7.0}},
		"language":     "pl",
		"instructions": true,
		"units":        "m",
		"elevation":    false,
	}
	if !reflect.DeepEqual(gotBody, wantBody) {
		t.Fatalf("request body\n got %v\nwant %v", gotBody, wantBody)
	}

	if len(route.Coordinates) != 6 || route.Coordinates[1] != [2]float64{21.01221234, 52.2309} {
		t.Fatalf("coordinates %v", route.Coordinates)
	}
	if route.DistanceMeters != 1234.56 || route.DurationSeconds != 888.84 {
		t.Fatalf("summary %v m, %v s", route.DistanceMeters, route.DurationSeconds)
	}
	if len(route.Steps) != 3 || route.Steps[1].WayPoints != [2]int{2, 5} || route.Steps[0].Name != "Marszałkowska" {
		t.Fatalf("steps %+v", route.Steps)
	}
}

func TestRoundTripWithoutKeyOrSeed(t *testing.T) {
	t.Parallel()

	var gotBody map[string]any
	var hasAuth bool
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, hasAuth = r.Header["Authorization"]
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write(fixture(t))
	})
	req := warsaw
	req.Seed = nil

	if _, err := NewClient(srv.URL, "").RoundTrip(context.Background(), req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hasAuth {
		t.Fatal("sent an Authorization header without a key")
	}
	roundTrip := gotBody["options"].(map[string]any)["round_trip"].(map[string]any)
	if _, ok := roundTrip["seed"]; ok {
		t.Fatalf("sent a seed: %v", roundTrip)
	}
}

func TestRoundTripMapsErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		status    int
		header    map[string]string
		body      string
		want      error
		wantORS   Error
		wantRetry time.Duration
	}{
		{"route not found", 404, nil, `{"error":{"code":2009,"message":"Route could not be found"},"info":{}}`, loop.ErrNoRoute, Error{Status: 404, Code: 2009, Message: "Route could not be found"}, 0},
		{"point not found", 404, nil, `{"error":{"code":2010,"message":"Point was not found"}}`, loop.ErrNoRoute, Error{Status: 404, Code: 2010, Message: "Point was not found"}, 0},
		{"length over the limit", 400, nil, `{"error":{"code":2004,"message":"Parameter value exceeds the maximum allowed limit"}}`, loop.ErrDistanceTooLarge, Error{Status: 400, Code: 2004, Message: "Parameter value exceeds the maximum allowed limit"}, 0},
		{"quota spent or key invalid", 403, nil, `{"error":"Daily quota reached"}`, loop.ErrAccessDenied, Error{Status: 403, Message: "Daily quota reached"}, 0},
		{"key rejected", 401, nil, `{"error":"Unauthorized"}`, loop.ErrProviderUnavailable, Error{Status: 401, Message: "Unauthorized"}, 0},
		{"internal error", 500, nil, `{"error":{"code":2099,"message":"Unknown internal error"}}`, loop.ErrProviderUnavailable, Error{Status: 500, Code: 2099, Message: "Unknown internal error"}, 0},
		{"not json", 502, nil, `<html>bad gateway</html>`, loop.ErrProviderUnavailable, Error{Status: 502}, 0},
		{"rate limit with Retry-After", 429, map[string]string{"Retry-After": "17"}, `{}`, loop.ErrRateLimited, Error{Status: 429}, 17 * time.Second},
		{"rate limit without Retry-After", 429, nil, `{}`, loop.ErrRateLimited, Error{Status: 429}, time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				for k, v := range tt.header {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})

			_, err := NewClient(srv.URL, "k").RoundTrip(context.Background(), warsaw)

			if !errors.Is(err, tt.want) {
				t.Fatalf("err %v, want %v", err, tt.want)
			}
			if got, ok := errors.AsType[*Error](err); !ok || *got != tt.wantORS {
				t.Fatalf("upstream detail %+v, want %+v", got, tt.wantORS)
			}
			if got := loop.RetryAfter(err); got != tt.wantRetry {
				t.Fatalf("retry after %s, want %s", got, tt.wantRetry)
			}
		})
	}
}

func TestRoundTripInvalidResponses(t *testing.T) {
	t.Parallel()

	bodies := map[string]string{
		"not json":          `nope`,
		"no features":       `{"features":[]}`,
		"one coordinate":    `{"features":[{"geometry":{"coordinates":[[21,52]]}}]}`,
		"short coordinate":  `{"features":[{"geometry":{"coordinates":[[21,52],[21]]}}]}`,
		"broken way points": `{"features":[{"geometry":{"coordinates":[[21,52],[21.1,52.1]]},"properties":{"segments":[{"steps":[{"way_points":[0]}]}]}}]}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			srv := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })

			_, err := NewClient(srv.URL, "k").RoundTrip(context.Background(), warsaw)

			if !errors.Is(err, ErrInvalidResponse) || !errors.Is(err, loop.ErrProviderUnavailable) {
				t.Fatalf("want an invalid response, got %v", err)
			}
		})
	}
}

func TestRoundTripTransportFailures(t *testing.T) {
	t.Parallel()

	slow := func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	tests := []struct {
		name string
		url  func(t *testing.T) string
		ctx  func() (context.Context, context.CancelFunc)
		opts []Option
		want error
	}{
		{"client timeout", func(t *testing.T) string { return serve(t, slow).URL }, background, []Option{WithTimeout(20 * time.Millisecond)}, loop.ErrProviderTimeout},
		{"caller deadline", func(t *testing.T) string { return serve(t, slow).URL }, func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 20*time.Millisecond)
		}, nil, loop.ErrProviderTimeout},
		{"caller cancel", func(t *testing.T) string { return serve(t, slow).URL }, func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx, cancel
		}, nil, context.Canceled},
		{"unreachable", func(*testing.T) string { return closed.URL }, background, nil, loop.ErrProviderUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := tt.ctx()
			defer cancel()

			_, err := NewClient(tt.url(t), "k", tt.opts...).RoundTrip(ctx, warsaw)

			if !errors.Is(err, tt.want) {
				t.Fatalf("err %v, want %v", err, tt.want)
			}
		})
	}
}

func background() (context.Context, context.CancelFunc) {
	return context.WithCancel(context.Background())
}
