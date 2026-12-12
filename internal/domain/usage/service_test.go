package usage

import (
	"context"
	"errors"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type fakeRepo struct {
	saved    []Attempt
	counts   map[Outcome]int
	from, to time.Time
	err      error
}

func (r *fakeRepo) Save(_ context.Context, a Attempt) error {
	if r.err != nil {
		return r.err
	}
	r.saved = append(r.saved, a)
	return nil
}

func (r *fakeRepo) CountByOutcome(_ context.Context, from, to time.Time) (map[Outcome]int, error) {
	r.from, r.to = from, to
	return r.counts, r.err
}

func TestNewAttempt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		at       time.Time
		distance int
		outcome  Outcome
		duration time.Duration
		wantErr  bool
	}{
		{"valid", noon, 5000, OutcomeServed, time.Second, false},
		{"zero time", time.Time{}, 5000, OutcomeServed, time.Second, true},
		{"zero distance", noon, 0, OutcomeServed, time.Second, true},
		{"unknown outcome", noon, 5000, Outcome("lost"), time.Second, true},
		{"negative duration", noon, 5000, OutcomeServed, -time.Second, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewAttempt(tt.at, tt.distance, tt.outcome, tt.duration)
			if got := errors.Is(err, ErrInvalidAttempt); got != tt.wantErr {
				t.Fatalf("err %v, want invalid %v", err, tt.wantErr)
			}
		})
	}
}

func TestRecord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		attempt Attempt
		repoErr error
		wantErr error
		saved   int
	}{
		{"stores a valid attempt", Attempt{At: noon, DistanceMeters: 5000, Outcome: OutcomeServed}, nil, nil, 1},
		{"rejects an invalid attempt", Attempt{At: noon, Outcome: OutcomeServed}, nil, ErrInvalidAttempt, 0},
		{"wraps a repository error", Attempt{At: noon, DistanceMeters: 5000, Outcome: OutcomeServed}, errBoom, errBoom, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := &fakeRepo{err: tt.repoErr}
			err := NewService(repo, func() time.Time { return noon }).Record(context.Background(), tt.attempt)

			if !errors.Is(err, tt.wantErr) || (tt.wantErr == nil && err != nil) {
				t.Fatalf("err %v, want %v", err, tt.wantErr)
			}
			if len(repo.saved) != tt.saved {
				t.Fatalf("saved %d, want %d", len(repo.saved), tt.saved)
			}
		})
	}
}

var errBoom = errors.New("boom")

func TestDaily(t *testing.T) {
	t.Parallel()

	t.Run("counts one UTC day and fills every outcome", func(t *testing.T) {
		t.Parallel()

		repo := &fakeRepo{counts: map[Outcome]int{OutcomeServed: 3, OutcomeNoRoute: 1}}
		warsawEvening := time.Date(2026, 12, 1, 23, 30, 0, 0, time.FixedZone("CET", 3600))

		s, err := NewService(repo, func() time.Time { return noon }).Daily(context.Background(), warsawEvening)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		wantDay := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		if !s.Day.Equal(wantDay) || !repo.from.Equal(wantDay) || !repo.to.Equal(wantDay.AddDate(0, 0, 1)) {
			t.Fatalf("day %s, range [%s, %s)", s.Day, repo.from, repo.to)
		}
		if s.Total != 4 || len(s.ByOutcome) != len(Outcomes) || s.ByOutcome[OutcomeServed] != 3 || s.ByOutcome[OutcomeCanceled] != 0 {
			t.Fatalf("summary %+v", s)
		}
	})

	t.Run("rejects a future day without a query", func(t *testing.T) {
		t.Parallel()

		repo := &fakeRepo{}
		_, err := NewService(repo, func() time.Time { return noon }).Daily(context.Background(), noon.AddDate(0, 0, 1))

		if !errors.Is(err, ErrFutureDay) || !repo.from.IsZero() {
			t.Fatalf("err %v, queried from %s", err, repo.from)
		}
	})

	t.Run("wraps a repository error", func(t *testing.T) {
		t.Parallel()

		_, err := NewService(&fakeRepo{err: errBoom}, func() time.Time { return noon }).Daily(context.Background(), noon)

		if !errors.Is(err, errBoom) {
			t.Fatalf("err %v", err)
		}
	})
}
