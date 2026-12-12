package quota

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/loop"
	"github.com/Muli94/moveyoura-api/internal/platform/ratelimit"
)

type fakeProvider struct {
	err   error
	calls int
}

func (p *fakeProvider) RoundTrip(context.Context, loop.Request) (loop.Route, error) {
	p.calls++
	return loop.Route{}, p.err
}

func fixedClock() func() time.Time {
	t := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	return func() time.Time { return t }
}

func TestProvider(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		perMinute   int
		perDay      int
		upstreamErr error
		wantErrs    []error
		wantRetry   time.Duration
		wantCalls   int
	}{
		{"minute budget spent", 1, 10, nil, []error{nil, loop.ErrRateLimited}, time.Minute, 1},
		{"day budget spent", 10, 1, nil, []error{nil, loop.ErrQuotaExhausted}, 24 * time.Hour, 1},
		{"access denied opens the breaker", 10, 10, loop.ErrAccessDenied, []error{loop.ErrQuotaExhausted, loop.ErrQuotaExhausted}, time.Hour, 1},
		{"other errors pass through", 10, 10, loop.ErrNoRoute, []error{loop.ErrNoRoute, loop.ErrNoRoute}, 0, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next := &fakeProvider{err: tt.upstreamErr}
			p := NewProvider(next, ratelimit.NewGovernor(tt.perMinute, tt.perDay, time.Hour, fixedClock()))

			var err error
			for i, want := range tt.wantErrs {
				_, err = p.RoundTrip(context.Background(), loop.Request{})
				if !errors.Is(err, want) || (want == nil && err != nil) {
					t.Fatalf("call %d: err %v, want %v", i+1, err, want)
				}
			}
			if got := loop.RetryAfter(err); got != tt.wantRetry {
				t.Fatalf("last retry after %s, want %s", got, tt.wantRetry)
			}
			if next.calls != tt.wantCalls {
				t.Fatalf("upstream called %d times, want %d", next.calls, tt.wantCalls)
			}
		})
	}
}
