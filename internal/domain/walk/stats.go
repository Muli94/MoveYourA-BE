package walk

import "time"

// Counted is what the counting rules need of one counted walk.
type Counted struct {
	LocalStartDate  time.Time
	DistanceMeters  int
	DurationSeconds int
}

func weekStarts(walks []Counted) map[time.Time]bool {
	weeks := make(map[time.Time]bool, len(walks))
	for _, w := range walks {
		weeks[StartOfWeek(w.LocalStartDate)] = true
	}
	return weeks
}

// WeeklyStreak counts consecutive weeks with at least one walk, up to the week of today. The current week joins the
// streak with its first walk; until then the weeks before it still count, and the streak breaks only when a whole
// week ends without a walk (the app's weeklyStreak).
func WeeklyStreak(walks []Counted, today time.Time) int {
	weeks := weekStarts(walks)
	week := StartOfWeek(today)
	if !weeks[week] {
		week = addWeeks(week, -1)
	}
	streak := 0
	for weeks[week] {
		streak++
		week = addWeeks(week, -1)
	}
	return streak
}

// LongestWeeklyStreak is the longest run of consecutive weeks with a walk, ever (the app's longestWeeklyStreak).
func LongestWeeklyStreak(walks []Counted) int {
	weeks := weekStarts(walks)
	longest := 0
	for week := range weeks {
		if weeks[addWeeks(week, -1)] {
			continue // not the first week of a run
		}
		run := 0
		for w := week; weeks[w]; w = addWeeks(w, 1) {
			run++
		}
		longest = max(longest, run)
	}
	return longest
}
