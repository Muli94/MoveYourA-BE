package loop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/usage"
)

type fakeProvider struct {
	route Route
	err   error
	calls int
}

func (p *fakeProvider) RoundTrip(context.Context, Request) (Route, error) {
	p.calls++
	return p.route, p.err
}

type fakeRecorder struct {
	attempts []usage.Attempt
	err      error
}

func (r *fakeRecorder) Record(_ context.Context, a usage.Attempt) error {
	r.attempts = append(r.attempts, a)
	return r.err
}

// steppingClock advances by step on every reading, so a call has a known duration.
func steppingClock(start time.Time, step time.Duration) func() time.Time {
	t := start
	return func() time.Time {
		now := t
		t = t.Add(step)
		return now
	}
}

var start = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func newService(p RouteProvider, r AttemptRecorder) *Service {
	return NewService(p, r, limits, steppingClock(start, 300*time.Millisecond), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestGenerateRecordsEveryOutcome(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want usage.Outcome
	}{
		{"served", nil, usage.OutcomeServed},
		{"no route", ErrNoRoute, usage.OutcomeNoRoute},
		{"provider refuses the length", ErrDistanceTooLarge, usage.OutcomeDistanceTooLarge},
		{"rate limited", &RetryError{Err: ErrRateLimited, After: time.Second}, usage.OutcomeRateLimited},
		{"quota exhausted", ErrQuotaExhausted, usage.OutcomeQuotaExhausted},
		{"access denied", fmt.Errorf("wrapped: %w", ErrAccessDenied), usage.OutcomeQuotaExhausted},
		{"timeout", ErrProviderTimeout, usage.OutcomeUpstreamTimeout},
		{"deadline", context.DeadlineExceeded, usage.OutcomeUpstreamTimeout},
		{"unavailable", ErrProviderUnavailable, usage.OutcomeUpstreamUnavailable},
		{"client gone", context.Canceled, usage.OutcomeCanceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			provider := &fakeProvider{route: Route{DistanceMeters: 5000}, err: tt.err}
			recorder := &fakeRecorder{}

			_, err := newService(provider, recorder).Generate(context.Background(), valid())

			if !errors.Is(err, tt.err) {
				t.Fatalf("err %v, want %v", err, tt.err)
			}
			want := usage.Attempt{At: start, DistanceMeters: 5000, Outcome: tt.want, Duration: 300 * time.Millisecond}
			if len(recorder.attempts) != 1 || recorder.attempts[0] != want {
				t.Fatalf("recorded %+v, want %+v", recorder.attempts, want)
			}
		})
	}
}

func TestGenerateRejectsInvalidRequestWithoutRoutingOrRecording(t *testing.T) {
	t.Parallel()

	provider, recorder := &fakeProvider{}, &fakeRecorder{}
	req := valid()
	req.DistanceMeters = 200_000

	_, err := newService(provider, recorder).Generate(context.Background(), req)

	if !errors.Is(err, ErrDistanceTooLarge) || provider.calls != 0 || len(recorder.attempts) != 0 {
		t.Fatalf("err %v, %d calls, %d records", err, provider.calls, len(recorder.attempts))
	}
}

func TestGenerateServesTheLoopWhenRecordingFails(t *testing.T) {
	t.Parallel()

	provider := &fakeProvider{route: Route{DistanceMeters: 5100}}

	route, err := newService(provider, &fakeRecorder{err: errors.New("db down")}).Generate(context.Background(), valid())

	if err != nil || route.DistanceMeters != 5100 {
		t.Fatalf("route %+v, err %v", route, err)
	}
}

func TestRetryAfter(t *testing.T) {
	t.Parallel()

	wrapped := fmt.Errorf("outer: %w", &RetryError{Err: ErrRateLimited, After: 17 * time.Second})

	if got := RetryAfter(wrapped); got != 17*time.Second {
		t.Fatalf("got %s", got)
	}
	if got := RetryAfter(ErrNoRoute); got != 0 {
		t.Fatalf("got %s", got)
	}
}
