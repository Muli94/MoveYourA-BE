package walk

import (
	"errors"
	"time"
)

// Dates in this package are calendar dates kept as midnight UTC, so they compare and step by days without any
// zone in the way. A walk's date is the date its start shows in the walker's time zone at that moment.

const daysPerWeek = 7

// ErrUnknownTimeZone means a name that is not an IANA time zone, such as Europe/Warsaw.
var ErrUnknownTimeZone = errors.New("walk: unknown time zone")

// LoadTimeZone returns the IANA time zone name. "Local" and "" are refused: they mean the server's zone.
func LoadTimeZone(name string) (*time.Location, error) {
	if name == "" || name == "Local" {
		return nil, ErrUnknownTimeZone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, ErrUnknownTimeZone
	}
	return loc, nil
}

// LocalDate returns the calendar date t shows in loc.
func LocalDate(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// StartOfWeek returns the Monday of the week date falls in.
func StartOfWeek(date time.Time) time.Time {
	daysSinceMonday := (int(date.Weekday()) + daysPerWeek - 1) % daysPerWeek
	return date.AddDate(0, 0, -daysSinceMonday)
}

// StartOfMonth returns the first day of the month date falls in.
func StartOfMonth(date time.Time) time.Time {
	y, m, _ := date.Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}

// addWeeks steps a date by whole weeks.
func addWeeks(date time.Time, weeks int) time.Time {
	return date.AddDate(0, 0, weeks*daysPerWeek)
}
