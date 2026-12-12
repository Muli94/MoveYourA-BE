package walk

import "time"

// Counting and plausibility rules (docs/profile-ranking.md §3 and §6, defaults accepted in docs/adr/0003).
// Monthly distances are public and competitive, and the app reports only distance and duration, so the checks are
// on those. They are first guesses, to be tuned on real walks.
const (
	// MinCountedMeters: shorter walks are ignored everywhere (the app's MIN_COUNTED_WALK_METERS).
	MinCountedMeters = 100
	// MinDurationSeconds: a shorter walk is not a walk.
	MinDurationSeconds = 60
	// MinSpeedKmh and MaxSpeedKmh bound the average speed; above it is running or a vehicle, which does not count.
	MinSpeedKmh = 1.5
	MaxSpeedKmh = 8.0
	// MaxRouteFactor: a walk may be at most this much longer than the loop it followed.
	MaxRouteFactor = 1.5
	// MaxDistanceMeters is the longest walk that counts.
	MaxDistanceMeters = 110_000
	// MaxCountedPerDay is how many walks a day count, per walker and local date.
	MaxCountedPerDay = 10
	// SyncWindow is how late an offline walk may arrive and still change its month's ranking.
	SyncWindow = 7 * 24 * time.Hour
	// ClockSkew is how far ahead of the server a device clock may be.
	ClockSkew = 5 * time.Minute
)

// FlagReason names the plausibility rule a flagged walk broke.
type FlagReason string

// Flag reasons, stored for tuning the rules later.
const (
	FlagStartsInFuture  FlagReason = "starts_in_future"
	FlagEndsInFuture    FlagReason = "ends_in_future"
	FlagEndsBeforeStart FlagReason = "ends_before_start"
	FlagTooShort        FlagReason = "too_short"
	FlagTooSlow         FlagReason = "too_slow"
	FlagTooFast         FlagReason = "too_fast"
	FlagLongerThanRoute FlagReason = "longer_than_route"
	FlagTooLong         FlagReason = "too_long"
	FlagTooManyToday    FlagReason = "too_many_today"
)

const (
	secondsPerHour = 3600.0
	metresPerKm    = 1000.0
)

// Assess decides whether a valid walk counts. countedToday is how many walks already count on its local date.
// A walk under the minimum is not assessed further: it does not count either way.
func Assess(in Input, now time.Time, countedToday int) (Status, FlagReason) {
	if in.DistanceMeters < MinCountedMeters {
		return StatusUnderMinimum, ""
	}
	if reason := implausible(in, now, countedToday); reason != "" {
		return StatusFlagged, reason
	}
	return StatusCounted, ""
}

func implausible(in Input, now time.Time, countedToday int) FlagReason {
	latest := now.Add(ClockSkew)
	switch {
	case in.StartedAt.After(latest):
		return FlagStartsInFuture
	case in.EndedAt.After(latest):
		return FlagEndsInFuture
	case !in.EndedAt.After(in.StartedAt):
		return FlagEndsBeforeStart
	case in.DurationSeconds < MinDurationSeconds:
		return FlagTooShort
	case in.DistanceMeters > MaxDistanceMeters:
		return FlagTooLong
	case float64(in.DistanceMeters) > MaxRouteFactor*float64(in.RouteDistanceMeters):
		return FlagLongerThanRoute
	}
	kmh := float64(in.DistanceMeters) / metresPerKm / (float64(in.DurationSeconds) / secondsPerHour)
	switch {
	case kmh < MinSpeedKmh:
		return FlagTooSlow
	case kmh > MaxSpeedKmh:
		return FlagTooFast
	case countedToday >= MaxCountedPerDay:
		return FlagTooManyToday
	}
	return ""
}

// ranked reports whether a walk with this status changes its month's ranking: it counts and arrived in time.
func ranked(status Status, endedAt, now time.Time) bool {
	return status == StatusCounted && now.Sub(endedAt) <= SyncWindow
}
