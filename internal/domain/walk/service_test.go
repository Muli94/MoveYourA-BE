package walk

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

var userID = uuid.MustParse("00000000-0000-4000-8000-000000000001")

type monthAdd struct {
	month  time.Time
	meters int
}

// fakeRepo keeps walks in memory and checks the transaction boundary.
type fakeRepo struct {
	walks        map[uuid.UUID]Walk
	countedToday int
	added        []monthAdd
	err          error
	inTx         bool
}

func (r *fakeRepo) Insert(_ context.Context, w Walk) (Walk, bool, error) {
	if r.err != nil {
		return Walk{}, false, r.err
	}
	if existing, ok := r.walks[w.ClientWalkID]; ok {
		return existing, false, nil
	}
	w.ID = uuid.New()
	r.walks[w.ClientWalkID] = w
	return w, true, nil
}

func (r *fakeRepo) CountCountedOn(context.Context, uuid.UUID, time.Time) (int, error) {
	return r.countedToday, nil
}

func (r *fakeRepo) AddToMonth(_ context.Context, _ uuid.UUID, month time.Time, meters int, _ time.Time) error {
	if !r.inTx {
		return errors.New("outside the transaction")
	}
	r.added = append(r.added, monthAdd{month, meters})
	return nil
}

func (r *fakeRepo) ListCounted(context.Context, uuid.UUID) ([]Counted, error) {
	return nil, r.err
}

func (r *fakeRepo) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	r.inTx = true
	defer func() { r.inTx = false }()
	return fn(ctx)
}

func newFake() *fakeRepo {
	return &fakeRepo{walks: map[uuid.UUID]Walk{}}
}

func record(t *testing.T, repo *fakeRepo, in Input) Recorded {
	t.Helper()
	rec, err := NewService(repo, repo, func() time.Time { return now }).Record(context.Background(), userID, in)
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	return rec
}

func TestRecordCountsAWalkForItsLocalMonth(t *testing.T) {
	t.Parallel()
	repo := newFake()
	in := validInput()

	rec := record(t, repo, in)

	w := rec.Walk
	if !rec.Created || w.Status != StatusCounted || !w.Ranked || w.UserID != userID {
		t.Fatalf("walk %+v", rec)
	}
	if !w.LocalStartDate.Equal(date(2026, 12, 2)) {
		t.Fatalf("local date %s", w.LocalStartDate)
	}
	if len(repo.added) != 1 || repo.added[0] != (monthAdd{date(2026, 12, 1), 4080}) {
		t.Fatalf("added %+v", repo.added)
	}
}

func TestRecordCutsTheMonthInTheWalkersTimeZone(t *testing.T) {
	t.Parallel()
	repo := newFake()
	in := validInput()
	// 23:30 on 31 December in Warsaw, uploaded on 1 January.
	in.StartedAt = time.Date(2026, 12, 31, 22, 30, 0, 0, time.UTC)
	in.EndedAt = in.StartedAt.Add(51 * time.Minute)

	svc := NewService(repo, repo, func() time.Time { return time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC) })
	rec, err := svc.Record(context.Background(), userID, in)
	if err != nil {
		t.Fatal(err)
	}

	if !rec.Walk.Month().Equal(date(2026, 12, 1)) || repo.added[0].month != date(2026, 12, 1) {
		t.Fatalf("month %s, added %+v", rec.Walk.Month(), repo.added)
	}
}

func TestRecordIsIdempotent(t *testing.T) {
	t.Parallel()
	repo := newFake()
	in := validInput()

	first := record(t, repo, in)
	second := record(t, repo, in)

	if !first.Created || second.Created || second.Walk.ID != first.Walk.ID {
		t.Fatalf("first %+v, second %+v", first, second)
	}
	if len(repo.added) != 1 {
		t.Fatalf("a repeated upload changed the month: %+v", repo.added)
	}
}

func TestRecordKeepsWalksThatDoNotCount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		change     func(*Input)
		wantStatus Status
	}{
		{"under the minimum", func(in *Input) { in.DistanceMeters = 80 }, StatusUnderMinimum},
		{"implausible", func(in *Input) { in.DurationSeconds = 600 }, StatusFlagged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newFake()
			in := validInput()
			tt.change(&in)

			rec := record(t, repo, in)

			if !rec.Created || rec.Walk.Status != tt.wantStatus || rec.Walk.Ranked || len(repo.added) != 0 {
				t.Fatalf("walk %+v, added %+v", rec.Walk, repo.added)
			}
		})
	}
}

func TestRecordLateWalkCountsButLeavesTheRankingAlone(t *testing.T) {
	t.Parallel()
	repo := newFake()
	in := validInput()
	in.StartedAt, in.EndedAt = now.AddDate(0, 0, -9), now.AddDate(0, 0, -9).Add(51*time.Minute)

	rec := record(t, repo, in)

	if rec.Walk.Status != StatusCounted || rec.Walk.Ranked || len(repo.added) != 0 {
		t.Fatalf("walk %+v, added %+v", rec.Walk, repo.added)
	}
}

func TestRecordRejectsAnInvalidWalkWithoutStoringIt(t *testing.T) {
	t.Parallel()
	repo := newFake()
	in := validInput()
	in.TimeZone = "nowhere"

	_, err := NewService(repo, repo, func() time.Time { return now }).Record(context.Background(), userID, in)

	if _, ok := errors.AsType[*ValidationError](err); !ok || len(repo.walks) != 0 {
		t.Fatalf("err %v, stored %d", err, len(repo.walks))
	}
}

func TestRecordWrapsARepositoryError(t *testing.T) {
	t.Parallel()
	repo := newFake()
	repo.err = errors.New("boom")

	_, err := NewService(repo, repo, func() time.Time { return now }).Record(context.Background(), userID, validInput())

	if !errors.Is(err, repo.err) {
		t.Fatalf("err %v", err)
	}
}
