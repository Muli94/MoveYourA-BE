package walk

import (
	"testing"
	"time"
)

// The cases of the app's profileSummary.test.ts: today is Wednesday 17 June 2026, its week starts on Monday the 15th.
var today = date(2026, 6, 17)

func weekWalk(weeksAgo int) Counted {
	return Counted{LocalStartDate: date(2026, 6, 15).AddDate(0, 0, -7*weeksAgo+2), DistanceMeters: 3000, DurationSeconds: 1800}
}

func weekWalks(weeksAgo ...int) []Counted {
	walks := make([]Counted, len(weeksAgo))
	for i, w := range weeksAgo {
		walks[i] = weekWalk(w)
	}
	return walks
}

func TestWeeklyStreak(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		walks []Counted
		want  int
	}{
		{"the current week plus the 3 before", weekWalks(0, 1, 2, 3), 4},
		{"keeps the previous weeks until the current week ends without a walk", weekWalks(1, 2, 3), 3},
		{"is 1 after a gap last week and a walk this week", weekWalks(0, 2, 3), 1},
		{"is 0 without a walk in the last two weeks", weekWalks(2, 3), 0},
		{"is 0 without walks", nil, 0},
		{"Monday counts for the week, the Sunday before does not", []Counted{
			{LocalStartDate: date(2026, 6, 15)}, {LocalStartDate: date(2026, 6, 14)},
		}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := WeeklyStreak(tt.walks, today); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLongestWeeklyStreak(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		walks []Counted
		want  int
	}{
		{"an older run longer than the current one", weekWalks(0, 1, 4, 5, 6, 7, 8), 5},
		{"several walks in one week are one week", append(weekWalks(0, 0, 0), weekWalk(1)), 2},
		{"runs across a year end", []Counted{
			{LocalStartDate: date(2026, 12, 28)}, {LocalStartDate: date(2027, 1, 4)}, {LocalStartDate: date(2027, 1, 11)},
		}, 3},
		{"no walks", nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := LongestWeeklyStreak(tt.walks); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}

	if got := WeeklyStreak(weekWalks(0, 1, 4, 5, 6, 7, 8), today); got != 2 {
		t.Fatalf("current streak %d, want 2", got)
	}
}

func TestWalkMonth(t *testing.T) {
	t.Parallel()

	w := Walk{LocalStartDate: date(2026, 12, 31)}
	if got := w.Month(); !got.Equal(date(2026, 12, 1)) {
		t.Fatalf("got %s", got.Format(time.DateOnly))
	}
}
