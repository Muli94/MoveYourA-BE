// Package usage keeps a ledger of routing attempts, so quota use and failure rates are visible across restarts.
// It never stores where a loop starts: a loop starts at the user's home.
package usage

import (
	"fmt"
	"time"
)

// Outcome is how one routing attempt ended.
type Outcome string

// Outcomes of a routing attempt. Adding one needs a migration: the database checks the list.
const (
	OutcomeServed              Outcome = "served"
	OutcomeNoRoute             Outcome = "no_route"
	OutcomeDistanceTooLarge    Outcome = "distance_too_large"
	OutcomeRateLimited         Outcome = "rate_limited"
	OutcomeQuotaExhausted      Outcome = "quota_exhausted"
	OutcomeUpstreamTimeout     Outcome = "upstream_timeout"
	OutcomeUpstreamUnavailable Outcome = "upstream_unavailable"
	OutcomeCanceled            Outcome = "canceled"
)

// Outcomes lists every outcome in a stable order.
var Outcomes = []Outcome{
	OutcomeServed, OutcomeNoRoute, OutcomeDistanceTooLarge, OutcomeRateLimited,
	OutcomeQuotaExhausted, OutcomeUpstreamTimeout, OutcomeUpstreamUnavailable, OutcomeCanceled,
}

// Valid reports whether o is one of Outcomes.
func (o Outcome) Valid() bool {
	for _, known := range Outcomes {
		if o == known {
			return true
		}
	}
	return false
}

// Attempt is one loop request that reached routing.
type Attempt struct {
	At             time.Time
	DistanceMeters int
	Outcome        Outcome
	Duration       time.Duration
}

// NewAttempt builds an attempt and checks its invariants.
func NewAttempt(at time.Time, distanceMeters int, outcome Outcome, duration time.Duration) (Attempt, error) {
	switch {
	case at.IsZero():
		return Attempt{}, fmt.Errorf("%w: no time", ErrInvalidAttempt)
	case distanceMeters <= 0:
		return Attempt{}, fmt.Errorf("%w: distance %d", ErrInvalidAttempt, distanceMeters)
	case !outcome.Valid():
		return Attempt{}, fmt.Errorf("%w: outcome %q", ErrInvalidAttempt, outcome)
	case duration < 0:
		return Attempt{}, fmt.Errorf("%w: duration %s", ErrInvalidAttempt, duration)
	}
	return Attempt{At: at, DistanceMeters: distanceMeters, Outcome: outcome, Duration: duration}, nil
}

// DailySummary counts the attempts of one UTC day by outcome. Every outcome is present, zero when unseen.
type DailySummary struct {
	Day       time.Time
	Total     int
	ByOutcome map[Outcome]int
}

// StartOfDay returns midnight UTC of the day t falls on.
func StartOfDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func newDailySummary(day time.Time, counts map[Outcome]int) DailySummary {
	s := DailySummary{Day: day, ByOutcome: make(map[Outcome]int, len(Outcomes))}
	for _, o := range Outcomes {
		s.ByOutcome[o] = counts[o]
		s.Total += counts[o]
	}
	return s
}
