// Package walk records the walks the app uploads and holds the counting rules Profile and Ranking are built on.
// It never stores a route, a start point or a position: a walk starts at the user's home.
package walk

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Outcome is how the walker ended the walk (the app's product.md §8). Both count.
type Outcome string

// Outcomes of a walk.
const (
	OutcomeCompleted  Outcome = "completed"
	OutcomeEndedEarly Outcome = "ended_early"
)

// Status says whether a walk counts. Only StatusCounted enters Profile and Ranking.
type Status string

// Statuses of a stored walk. Adding one needs a migration: the database checks the list.
const (
	StatusCounted      Status = "counted"
	StatusUnderMinimum Status = "under_minimum"
	StatusFlagged      Status = "flagged"
)

// Input is one walk as the app uploads it.
type Input struct {
	// ClientWalkID is made by the app; a second upload with the same one returns the stored walk.
	ClientWalkID uuid.UUID
	StartedAt    time.Time
	EndedAt      time.Time
	// TimeZone is the device's IANA time zone at the start.
	TimeZone                string
	DistanceMeters          int
	DurationSeconds         int
	Outcome                 Outcome
	RequestedDistanceMeters int
	RouteDistanceMeters     int
}

// Walk is a stored walk.
type Walk struct {
	Input
	ID     uuid.UUID
	UserID uuid.UUID
	// LocalStartDate is the date of the start in TimeZone; weeks and months are cut on it.
	LocalStartDate time.Time
	Status         Status
	// FlagReason says which plausibility rule a flagged walk broke; empty otherwise.
	FlagReason FlagReason
	// Ranked reports whether the walk added its distance to its month's ranking.
	Ranked     bool
	RecordedAt time.Time
}

// Month is the first day of the month the walk counts for.
func (w Walk) Month() time.Time {
	return StartOfMonth(w.LocalStartDate)
}

// ValidationError lists every field of an Input that breaks a rule, keyed by its name in the API.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	names := make([]string, 0, len(e.Fields))
	for name := range e.Fields {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = name + " " + e.Fields[name]
	}
	return "walk: invalid: " + strings.Join(parts, "; ")
}

// Validate checks the shape of the input. Values that are well formed but implausible are not errors:
// Assess flags them, so the walk is kept as evidence.
func (in Input) Validate() error {
	fields := map[string]string{}
	if in.ClientWalkID == uuid.Nil {
		fields["clientWalkId"] = "must be a UUID"
	}
	if in.StartedAt.IsZero() {
		fields["startedAt"] = "is required"
	}
	if in.EndedAt.IsZero() {
		fields["endedAt"] = "is required"
	}
	if _, err := LoadTimeZone(in.TimeZone); err != nil {
		fields["timeZone"] = "must be an IANA time zone such as Europe/Warsaw"
	}
	nonNegative(fields, "distanceMeters", in.DistanceMeters)
	nonNegative(fields, "durationSeconds", in.DurationSeconds)
	positive(fields, "requestedDistanceMeters", in.RequestedDistanceMeters)
	positive(fields, "routeDistanceMeters", in.RouteDistanceMeters)
	if in.Outcome != OutcomeCompleted && in.Outcome != OutcomeEndedEarly {
		fields["outcome"] = "must be completed or ended_early"
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func nonNegative(fields map[string]string, name string, v int) {
	if v < 0 || v > math.MaxInt32 {
		fields[name] = "must be a whole number from 0"
	}
}

func positive(fields map[string]string, name string, v int) {
	if v <= 0 || v > math.MaxInt32 {
		fields[name] = "must be a whole number above 0"
	}
}
