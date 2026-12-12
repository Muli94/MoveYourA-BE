package profile

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/ranking"
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
)

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// The cases of the app's profileSummary.test.ts: today is Wednesday 17 June 2026.
var (
	today = date(2026, 6, 17)
	user  = account.User{
		ID:               uuid.MustParse("00000000-0000-4000-8000-000000000001"),
		DisplayName:      "Wędrowny Wiesiek",
		CreatedAt:        time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC),
		WeeklyGoalMeters: account.DefaultWeeklyGoalMeters,
	}
)

func walkOn(d time.Time, meters int) walk.Counted {
	return walk.Counted{LocalStartDate: d, DistanceMeters: meters, DurationSeconds: 1800}
}

func TestBuildWeekIncludesMondayAndNotTheSundayBefore(t *testing.T) {
	t.Parallel()

	s := Build(user, []walk.Counted{walkOn(date(2026, 6, 14), 4000), walkOn(date(2026, 6, 15), 1000)}, nil, today, time.UTC)

	if s.Week != (Week{DistanceMeters: 1000, GoalMeters: 15_000, WalkCount: 1, StreakWeeks: 2}) {
		t.Fatalf("week %+v", s.Week)
	}
}

func TestBuildAllTimeAndRecords(t *testing.T) {
	t.Parallel()

	s := Build(user, []walk.Counted{walkOn(date(2026, 6, 1), 1000), walkOn(date(2026, 6, 2), 4000)}, nil, today, time.UTC)

	if s.AllTime != (AllTime{DistanceMeters: 5000, WalkCount: 2, DurationSeconds: 3600}) {
		t.Fatalf("all time %+v", s.AllTime)
	}
	if *s.Records.AverageWalkMeters != 2500 || *s.Records.LongestWalkMeters != 4000 || *s.Records.LongestStreakWeeks != 1 {
		t.Fatalf("records %d %d %d", *s.Records.AverageWalkMeters, *s.Records.LongestWalkMeters, *s.Records.LongestStreakWeeks)
	}
}

func TestBuildRoundsTheAverage(t *testing.T) {
	t.Parallel()

	s := Build(user, []walk.Counted{walkOn(date(2026, 6, 1), 1000), walkOn(date(2026, 6, 2), 1001)}, nil, today, time.UTC)

	if *s.Records.AverageWalkMeters != 1001 { // 1000.5 rounds half away from zero
		t.Fatalf("average %d", *s.Records.AverageWalkMeters)
	}
}

func TestBuildWalkingSince(t *testing.T) {
	t.Parallel()

	if s := Build(user, []walk.Counted{walkOn(date(2026, 3, 20), 3000)}, nil, today, time.UTC); !s.WalkingSince.Equal(date(2026, 3, 1)) {
		t.Fatalf("with walks %s", s.WalkingSince)
	}
	newUser := user
	newUser.CreatedAt = time.Date(2026, 5, 9, 12, 0, 0, 0, time.UTC)
	if s := Build(newUser, nil, nil, today, time.UTC); !s.WalkingSince.Equal(date(2026, 5, 1)) {
		t.Fatalf("without walks %s", s.WalkingSince)
	}
	// Created at 23:30 UTC on 31 May is already June in Warsaw.
	newUser.CreatedAt = time.Date(2026, 5, 31, 23, 30, 0, 0, time.UTC)
	warsaw, _ := time.LoadLocation("Europe/Warsaw")
	if s := Build(newUser, nil, nil, today, warsaw); !s.WalkingSince.Equal(date(2026, 6, 1)) {
		t.Fatalf("in Warsaw %s", s.WalkingSince)
	}
}

func TestBuildIsZerosAndNullsWithoutWalks(t *testing.T) {
	t.Parallel()

	s := Build(user, nil, nil, today, time.UTC)

	if s.AllTime != (AllTime{}) || s.Week != (Week{GoalMeters: 15_000}) || s.Records != (Records{}) || s.Ranking != nil {
		t.Fatalf("summary %+v", s)
	}
	if s.DisplayName != user.DisplayName {
		t.Fatalf("name %q", s.DisplayName)
	}
}

type fakeWalks struct {
	walks []walk.Counted
	err   error
}

func (f fakeWalks) Counted(context.Context, uuid.UUID) ([]walk.Counted, error) { return f.walks, f.err }

type fakeStandings struct{ month time.Time }

func (f *fakeStandings) Standing(_ context.Context, _ account.User, month time.Time) (*ranking.Standing, error) {
	f.month = month
	return &ranking.Standing{Month: month, Entry: ranking.Entry{Place: 27, DistanceMeters: 4200}, RankedCount: 56}, nil
}

func TestGetCutsTodayInTheCallersTimeZone(t *testing.T) {
	t.Parallel()
	standings := &fakeStandings{}
	// 23:30 UTC on 30 June is 1 July in Warsaw.
	svc := NewService(fakeWalks{}, standings, func() time.Time { return time.Date(2026, 6, 30, 23, 30, 0, 0, time.UTC) })
	warsaw, _ := time.LoadLocation("Europe/Warsaw")

	s, err := svc.Get(context.Background(), user, warsaw)
	if err != nil {
		t.Fatal(err)
	}

	if !standings.month.Equal(date(2026, 7, 1)) || s.Ranking == nil || s.Ranking.Entry.Place != 27 {
		t.Fatalf("month %s, ranking %+v", standings.month, s.Ranking)
	}
}

func TestGetReturnsAWalkError(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	svc := NewService(fakeWalks{err: boom}, &fakeStandings{}, time.Now)

	if _, err := svc.Get(context.Background(), user, time.UTC); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
}
