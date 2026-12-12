package walk

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func warsaw(t *testing.T) *time.Location {
	t.Helper()
	loc, err := LoadTimeZone("Europe/Warsaw")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestLoadTimeZone(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", "Local", "Mars/Olympus", "../etc/passwd"} {
		if _, err := LoadTimeZone(name); !errors.Is(err, ErrUnknownTimeZone) {
			t.Errorf("%q: err %v, want ErrUnknownTimeZone", name, err)
		}
	}
	for _, name := range []string{"UTC", "Europe/Warsaw", "America/Los_Angeles"} {
		if _, err := LoadTimeZone(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestLocalDate(t *testing.T) {
	t.Parallel()
	loc := warsaw(t)

	// 23:30 on 31 December in Warsaw is 22:30 UTC: it counts for December wherever the server runs.
	newYearsEve := time.Date(2026, 12, 31, 22, 30, 0, 0, time.UTC)
	if got := LocalDate(newYearsEve, loc); !got.Equal(date(2026, 12, 31)) {
		t.Fatalf("got %s", got)
	}
	// 23:30 UTC on 31 December is already 1 January in Warsaw.
	if got := LocalDate(newYearsEve.Add(time.Hour), loc); !got.Equal(date(2027, 1, 1)) {
		t.Fatalf("got %s", got)
	}
}

func TestStartOfWeekAndMonth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		in        time.Time
		wantWeek  time.Time
		wantMonth time.Time
	}{
		{"a Sunday", date(2026, 6, 21), date(2026, 6, 15), date(2026, 6, 1)},
		{"a Monday", date(2026, 6, 15), date(2026, 6, 15), date(2026, 6, 1)},
		{"a Wednesday", date(2026, 6, 17), date(2026, 6, 15), date(2026, 6, 1)},
		{"across a month", date(2026, 7, 2), date(2026, 6, 29), date(2026, 7, 1)},
		{"across DST", date(2026, 3, 31), date(2026, 3, 30), date(2026, 3, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := StartOfWeek(tt.in); !got.Equal(tt.wantWeek) || got.Weekday() != time.Monday {
				t.Errorf("week %s, want %s", got, tt.wantWeek)
			}
			if got := StartOfMonth(tt.in); !got.Equal(tt.wantMonth) {
				t.Errorf("month %s, want %s", got, tt.wantMonth)
			}
		})
	}
}

var now = time.Date(2026, 12, 2, 16, 0, 0, 0, time.UTC)

// validInput is a 4 km walk in 51 minutes that ended an hour ago.
func validInput() Input {
	return Input{
		ClientWalkID:            uuid.MustParse("6f1c0b8e-2f0a-4c2e-9a51-6f0e3d7b1a2c"),
		StartedAt:               now.Add(-111 * time.Minute),
		EndedAt:                 now.Add(-60 * time.Minute),
		TimeZone:                "Europe/Warsaw",
		DistanceMeters:          4080,
		DurationSeconds:         3060,
		Outcome:                 OutcomeCompleted,
		RequestedDistanceMeters: 4000,
		RouteDistanceMeters:     4120,
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(*Input)
		field  string
	}{
		{"no client id", func(in *Input) { in.ClientWalkID = uuid.Nil }, "clientWalkId"},
		{"no start", func(in *Input) { in.StartedAt = time.Time{} }, "startedAt"},
		{"no end", func(in *Input) { in.EndedAt = time.Time{} }, "endedAt"},
		{"unknown zone", func(in *Input) { in.TimeZone = "Warsaw" }, "timeZone"},
		{"negative distance", func(in *Input) { in.DistanceMeters = -1 }, "distanceMeters"},
		{"negative duration", func(in *Input) { in.DurationSeconds = -1 }, "durationSeconds"},
		{"unknown outcome", func(in *Input) { in.Outcome = "abandoned" }, "outcome"},
		{"no requested distance", func(in *Input) { in.RequestedDistanceMeters = 0 }, "requestedDistanceMeters"},
		{"no route distance", func(in *Input) { in.RouteDistanceMeters = 0 }, "routeDistanceMeters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			in := validInput()
			tt.change(&in)

			ve, ok := errors.AsType[*ValidationError](in.Validate())
			if !ok || len(ve.Fields) != 1 || ve.Fields[tt.field] == "" {
				t.Fatalf("got %v, want one error on %s", ve, tt.field)
			}
		})
	}

	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		if err := validInput().Validate(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("reports every field at once", func(t *testing.T) {
		t.Parallel()
		ve, ok := errors.AsType[*ValidationError](Input{}.Validate())
		if !ok || len(ve.Fields) != 7 { // zero distance and duration are valid
			t.Fatalf("got %v", ve)
		}
	})
}

func TestAssess(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		change       func(*Input)
		countedToday int
		wantStatus   Status
		wantReason   FlagReason
	}{
		{"a plausible walk counts", func(*Input) {}, 0, StatusCounted, ""},
		{"ended early counts", func(in *Input) { in.Outcome = OutcomeEndedEarly }, 0, StatusCounted, ""},
		{"99 m is under the minimum", func(in *Input) { in.DistanceMeters = 99 }, 0, StatusUnderMinimum, ""},
		{"100 m is assessed", func(in *Input) { in.DistanceMeters, in.DurationSeconds = 100, 120 }, 0, StatusCounted, ""},
		{"under the minimum wins over a flag", func(in *Input) { in.DistanceMeters, in.DurationSeconds = 50, 1 }, 0, StatusUnderMinimum, ""},
		{"starts in the future", func(in *Input) { in.StartedAt, in.EndedAt = now.Add(time.Hour), now.Add(2*time.Hour) }, 0, StatusFlagged, FlagStartsInFuture},
		{"a small clock skew is fine", func(in *Input) { in.EndedAt = now.Add(4 * time.Minute) }, 0, StatusCounted, ""},
		{"ends in the future", func(in *Input) { in.EndedAt = now.Add(10 * time.Minute) }, 0, StatusFlagged, FlagEndsInFuture},
		{"ends before it starts", func(in *Input) { in.EndedAt = in.StartedAt }, 0, StatusFlagged, FlagEndsBeforeStart},
		{"under a minute", func(in *Input) { in.DistanceMeters, in.DurationSeconds = 120, 59 }, 0, StatusFlagged, FlagTooShort},
		{"too slow", func(in *Input) { in.DurationSeconds = 3 * 3600 }, 0, StatusFlagged, FlagTooSlow},
		{"too fast", func(in *Input) { in.DurationSeconds = 1200 }, 0, StatusFlagged, FlagTooFast},
		{"8 km/h exactly counts", func(in *Input) { in.DistanceMeters, in.DurationSeconds = 4000, 1800 }, 0, StatusCounted, ""},
		{"much longer than the loop", func(in *Input) { in.DistanceMeters, in.DurationSeconds = 6200, 4*3600 }, 0, StatusFlagged, FlagLongerThanRoute},
		{"longer than 110 km", func(in *Input) {
			in.DistanceMeters, in.RouteDistanceMeters, in.DurationSeconds = 110_001, 100_000, 20*3600
		}, 0, StatusFlagged, FlagTooLong},
		{"the 10th walk of the day counts", func(*Input) {}, 9, StatusCounted, ""},
		{"the 11th walk of the day is flagged", func(*Input) {}, 10, StatusFlagged, FlagTooManyToday},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			in := validInput()
			tt.change(&in)

			status, reason := Assess(in, now, tt.countedToday)

			if status != tt.wantStatus || reason != tt.wantReason {
				t.Fatalf("got %s/%s, want %s/%s", status, reason, tt.wantStatus, tt.wantReason)
			}
		})
	}
}

func TestRanked(t *testing.T) {
	t.Parallel()

	switch {
	case !ranked(StatusCounted, now.Add(-SyncWindow), now):
		t.Error("a walk at the edge of the sync window must change its month")
	case ranked(StatusCounted, now.Add(-SyncWindow-time.Second), now):
		t.Error("a walk past the sync window must not change its month")
	case ranked(StatusFlagged, now, now), ranked(StatusUnderMinimum, now, now):
		t.Error("only counted walks are ranked")
	}
}
