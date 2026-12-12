//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/ranking"
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
	"github.com/Muli94/moveyoura-api/internal/platform/postgres"
	"github.com/Muli94/moveyoura-api/internal/platform/postgres/postgrestest"
)

var (
	now      = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	december = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
)

func provision(t *testing.T, pool *pgxpool.Pool, n byte, name string, proUntil *time.Time) account.User {
	t.Helper()
	var id uuid.UUID
	id[0], id[15] = 0x10, n
	u, err := NewAccountRepository(pool).Provision(context.Background(), account.User{
		ID: id, DisplayName: name, CreatedAt: now, WeeklyGoalMeters: account.DefaultWeeklyGoalMeters, ProUntil: proUntil,
	})
	if err != nil {
		t.Fatalf("provision %s: %v", name, err)
	}
	return u
}

func storedWalk(userID uuid.UUID, clientID string, start time.Time, meters int, status walk.Status) walk.Walk {
	w := walk.Walk{
		Input: walk.Input{
			ClientWalkID: uuid.MustParse(clientID), StartedAt: start, EndedAt: start.Add(50 * time.Minute),
			TimeZone: "Europe/Warsaw", DistanceMeters: meters, DurationSeconds: 3000, Outcome: walk.OutcomeCompleted,
			RequestedDistanceMeters: 4000, RouteDistanceMeters: 4100,
		},
		UserID:         userID,
		LocalStartDate: walk.LocalDate(start, time.UTC),
		Status:         status,
		Ranked:         status == walk.StatusCounted,
		RecordedAt:     now,
	}
	if status == walk.StatusFlagged {
		w.FlagReason = walk.FlagTooFast
	}
	return w
}

func TestAccountRepositoryKeepsTheNameAndRefreshesPro(t *testing.T) {
	pool := postgrestest.Start(t)
	later := now.AddDate(0, 1, 0)

	first := provision(t, pool, 1, "Ala", nil)
	again := provision(t, pool, 1, "Someone Else", &later)

	if again.DisplayName != "Ala" || !again.CreatedAt.Equal(first.CreatedAt) || again.ProUntil == nil || !again.ProUntil.Equal(later) {
		t.Fatalf("first %+v, again %+v", first, again)
	}
	if again.WeeklyGoalMeters != 15_000 {
		t.Fatalf("goal %d", again.WeeklyGoalMeters)
	}
}

func TestAccountRepositoryRejectsAnOverlongName(t *testing.T) {
	pool := postgrestest.Start(t)

	_, err := NewAccountRepository(pool).Provision(context.Background(), account.User{
		ID: uuid.New(), DisplayName: "A name far longer than thirty characters", CreatedAt: now, WeeklyGoalMeters: 15_000,
	})

	if err == nil {
		t.Fatal("the database accepted a name outside its check constraint")
	}
}

func TestWalkRepository(t *testing.T) {
	pool := postgrestest.Start(t)
	repo := NewWalkRepository(pool)
	ctx := context.Background()
	u := provision(t, pool, 1, "Ala", nil)
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	w := storedWalk(u.ID, "6f1c0b8e-2f0a-4c2e-9a51-6f0e3d7b1a2c", start, 4080, walk.StatusCounted)
	stored, created, err := repo.Insert(ctx, w)
	if err != nil || !created || stored.ID == uuid.Nil {
		t.Fatalf("insert: %+v, created %v, err %v", stored, created, err)
	}
	if stored.DistanceMeters != 4080 || !stored.StartedAt.Equal(start) || !stored.LocalStartDate.Equal(december) || stored.FlagReason != "" {
		t.Fatalf("stored %+v", stored)
	}

	w.DistanceMeters = 9999
	again, created, err := repo.Insert(ctx, w)
	if err != nil || created || again.ID != stored.ID || again.DistanceMeters != 4080 {
		t.Fatalf("repeat: %+v, created %v, err %v", again, created, err)
	}

	flagged := storedWalk(u.ID, "11111111-2f0a-4c2e-9a51-6f0e3d7b1a2c", start.Add(time.Hour), 9000, walk.StatusFlagged)
	if got, _, err := repo.Insert(ctx, flagged); err != nil || got.FlagReason != walk.FlagTooFast {
		t.Fatalf("flagged %+v, err %v", got, err)
	}
	if _, _, err := repo.Insert(ctx, storedWalk(u.ID, "22222222-2f0a-4c2e-9a51-6f0e3d7b1a2c", start.AddDate(0, 0, -20), 3000, walk.StatusCounted)); err != nil {
		t.Fatal(err)
	}

	n, err := repo.CountCountedOn(ctx, u.ID, december)
	if err != nil || n != 1 {
		t.Fatalf("counted on the day %d, err %v", n, err)
	}
	counted, err := repo.ListCounted(ctx, u.ID)
	if err != nil || len(counted) != 2 || counted[0].DistanceMeters != 3000 || counted[1].DistanceMeters != 4080 {
		t.Fatalf("counted %+v, err %v", counted, err)
	}
}

func TestWalkRepositoryRefusesARankedWalkThatDoesNotCount(t *testing.T) {
	pool := postgrestest.Start(t)
	u := provision(t, pool, 1, "Ala", nil)
	w := storedWalk(u.ID, "6f1c0b8e-2f0a-4c2e-9a51-6f0e3d7b1a2c", now, 50, walk.StatusUnderMinimum)
	w.Ranked = true

	if _, _, err := NewWalkRepository(pool).Insert(context.Background(), w); err == nil {
		t.Fatal("the database accepted a ranked walk under the minimum")
	}
}

func TestRankingRepository(t *testing.T) {
	pool := postgrestest.Start(t)
	walks := NewWalkRepository(pool)
	rankings := NewRankingRepository(pool)
	ctx := context.Background()
	pro, lapsed := now.AddDate(0, 1, 0), now.Add(-time.Hour)

	marta := provision(t, pool, 1, "Marta", &pro)
	kuba := provision(t, pool, 2, "Kuba", &pro)
	ola := provision(t, pool, 3, "Ola", &pro)
	ewa := provision(t, pool, 4, "Ewa", &pro)
	free := provision(t, pool, 5, "Bez Pro", nil)
	gone := provision(t, pool, 6, "Po Pro", &lapsed)

	add := func(u account.User, month time.Time, meters int, at time.Time) {
		t.Helper()
		if err := walks.AddToMonth(ctx, u.ID, month, meters, at); err != nil {
			t.Fatal(err)
		}
	}
	add(marta, december, 6000, now)
	add(marta, december, 5720, now) // totals add up: 11 720
	add(ola, december, 4080, now.Add(-2*time.Hour))
	add(kuba, december, 4080, now.Add(-time.Hour)) // ties with Ola, who got there first
	add(ewa, december, 2500, now)
	add(free, december, 50_000, now)
	add(gone, december, 40_000, now)
	add(ewa, december.AddDate(0, -1, 0), 99_000, now) // another month

	count, err := rankings.Count(ctx, december, now)
	if err != nil || count != 4 {
		t.Fatalf("count %d, err %v", count, err)
	}
	page, err := rankings.Page(ctx, december, now, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name   string
		place  int
		meters int
	}{{"Marta", 1, 11_720}, {"Ola", 2, 4080}, {"Kuba", 2, 4080}, {"Ewa", 4, 2500}}
	if len(page) != len(want) {
		t.Fatalf("page %+v", page)
	}
	for i, w := range want {
		if page[i].DisplayName != w.name || page[i].Place != w.place || page[i].DistanceMeters != w.meters {
			t.Fatalf("row %d: %+v, want %+v", i, page[i], w)
		}
	}

	second, err := rankings.Page(ctx, december, now, 2, 2)
	if err != nil || len(second) != 2 || second[0].DisplayName != "Kuba" || second[0].Place != 2 || second[1].Place != 4 {
		t.Fatalf("second page %+v, err %v", second, err)
	}

	pos, ranked, err := rankings.Position(ctx, december, now, kuba.ID)
	if err != nil || !ranked || pos.Place != 2 || pos.DistanceMeters != 4080 {
		t.Fatalf("Kuba %+v %v, err %v", pos, ranked, err)
	}
	if _, ranked, err := rankings.Position(ctx, december, now, free.ID); err != nil || ranked {
		t.Fatalf("a walker without Pro is ranked: %v, err %v", ranked, err)
	}
}

func TestWalkAndMonthCommitTogether(t *testing.T) {
	pool := postgrestest.Start(t)
	ctx := context.Background()
	u := provision(t, pool, 1, "Ala", nil)
	walks := NewWalkRepository(pool)
	errBoom := errors.New("boom")

	err := postgres.NewTxManager(pool).WithinTx(ctx, func(ctx context.Context) error {
		if _, _, err := walks.Insert(ctx, storedWalk(u.ID, "6f1c0b8e-2f0a-4c2e-9a51-6f0e3d7b1a2c", now, 4080, walk.StatusCounted)); err != nil {
			return err
		}
		if err := walks.AddToMonth(ctx, u.ID, december, 4080, now); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("err %v", err)
	}

	counted, _ := walks.ListCounted(ctx, u.ID)
	pro := now.AddDate(0, 1, 0)
	_ = provision(t, pool, 1, "Ala", &pro)
	_, ranked, _ := NewRankingRepository(pool).Position(ctx, december, now, u.ID)
	if len(counted) != 0 || ranked {
		t.Fatalf("a rolled-back walk left %d walks, ranked %v", len(counted), ranked)
	}
	var _ ranking.Repository = NewRankingRepository(pool)
	var _ walk.Repository = walks
	var _ account.Repository = NewAccountRepository(pool)
}
