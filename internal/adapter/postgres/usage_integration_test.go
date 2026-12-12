//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/usage"
	"github.com/Muli94/moveyoura-api/internal/platform/postgres/postgrestest"
)

func TestUsageRepository(t *testing.T) {
	pool := postgrestest.Start(t)
	repo := NewUsageRepository(pool)
	ctx := context.Background()
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	attempts := []usage.Attempt{
		{At: day.Add(-time.Second), DistanceMeters: 5000, Outcome: usage.OutcomeServed, Duration: time.Second},
		{At: day, DistanceMeters: 5000, Outcome: usage.OutcomeServed, Duration: time.Second},
		{At: day.Add(12 * time.Hour), DistanceMeters: 3000, Outcome: usage.OutcomeServed, Duration: 2 * time.Second},
		{At: day.Add(23 * time.Hour), DistanceMeters: 99_000, Outcome: usage.OutcomeNoRoute, Duration: 3 * time.Second},
		{At: day.AddDate(0, 0, 1), DistanceMeters: 5000, Outcome: usage.OutcomeCanceled},
	}
	for _, a := range attempts {
		if err := repo.Save(ctx, a); err != nil {
			t.Fatalf("save %+v: %v", a, err)
		}
	}

	counts, err := repo.CountByOutcome(ctx, day, day.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}

	want := map[usage.Outcome]int{usage.OutcomeServed: 2, usage.OutcomeNoRoute: 1}
	if len(counts) != len(want) || counts[usage.OutcomeServed] != 2 || counts[usage.OutcomeNoRoute] != 1 {
		t.Fatalf("counts %v, want %v", counts, want)
	}
}

func TestUsageRepositoryRejectsUnknownOutcome(t *testing.T) {
	repo := NewUsageRepository(postgrestest.Start(t))

	err := repo.Save(context.Background(), usage.Attempt{At: time.Now(), DistanceMeters: 5000, Outcome: "lost"})

	if err == nil {
		t.Fatal("the database accepted an outcome outside its check constraint")
	}
}
