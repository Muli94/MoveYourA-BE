// Package profile builds everything the Profile screen shows from a walker's counted walks and ranking row.
// The rules are the app's (its buildProfileSummary); the app's tests are their executable version.
package profile

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/ranking"
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
)

// Week is the current week, Monday to Sunday.
type Week struct {
	DistanceMeters int
	GoalMeters     int
	WalkCount      int
	StreakWeeks    int
}

// AllTime sums every counted walk.
type AllTime struct {
	DistanceMeters  int
	WalkCount       int
	DurationSeconds int
}

// Records are nil before the first counted walk.
type Records struct {
	LongestWalkMeters  *int
	LongestStreakWeeks *int
	// AverageWalkMeters is rounded to the nearest metre.
	AverageWalkMeters *int
}

// Summary is the Profile screen.
type Summary struct {
	DisplayName string
	// WalkingSince is the month of the first counted walk; with no walks, the month the account was created.
	WalkingSince time.Time
	Week         Week
	// Ranking is the walker's row this month; nil when they are not ranked.
	Ranking *ranking.Standing
	AllTime AllTime
	Records Records
}

// Build computes the summary. today is the walker's current local date.
func Build(user account.User, walks []walk.Counted, standing *ranking.Standing, today time.Time, loc *time.Location) Summary {
	s := Summary{
		DisplayName:  user.DisplayName,
		WalkingSince: walk.StartOfMonth(walk.LocalDate(user.CreatedAt, loc)),
		Week:         Week{GoalMeters: user.WeeklyGoalMeters, StreakWeeks: walk.WeeklyStreak(walks, today)},
		Ranking:      standing,
	}
	weekStart := walk.StartOfWeek(today)
	longest := 0
	for i, w := range walks {
		if i == 0 || w.LocalStartDate.Before(s.WalkingSince) {
			s.WalkingSince = walk.StartOfMonth(w.LocalStartDate)
		}
		if !w.LocalStartDate.Before(weekStart) && !w.LocalStartDate.After(today) {
			s.Week.DistanceMeters += w.DistanceMeters
			s.Week.WalkCount++
		}
		s.AllTime.DistanceMeters += w.DistanceMeters
		s.AllTime.WalkCount++
		s.AllTime.DurationSeconds += w.DurationSeconds
		longest = max(longest, w.DistanceMeters)
	}
	if len(walks) == 0 {
		return s
	}
	streak := walk.LongestWeeklyStreak(walks)
	average := int(math.Round(float64(s.AllTime.DistanceMeters) / float64(s.AllTime.WalkCount)))
	s.Records = Records{LongestWalkMeters: &longest, LongestStreakWeeks: &streak, AverageWalkMeters: &average}
	return s
}

// WalkLister reads a walker's counted walks; *walk.Service implements it.
type WalkLister interface {
	Counted(ctx context.Context, userID uuid.UUID) ([]walk.Counted, error)
}

// StandingReader reads a walker's ranking row; *ranking.Service implements it.
type StandingReader interface {
	Standing(ctx context.Context, user account.User, month time.Time) (*ranking.Standing, error)
}

// Service builds profiles.
type Service struct {
	walks     WalkLister
	standings StandingReader
	now       func() time.Time
}

// NewService returns a Service. now is the clock; production passes time.Now.
func NewService(walks WalkLister, standings StandingReader, now func() time.Time) *Service {
	return &Service{walks: walks, standings: standings, now: now}
}

// Get builds the profile of user as seen in the time zone loc, where "this week" and "this month" are cut.
func (s *Service) Get(ctx context.Context, user account.User, loc *time.Location) (Summary, error) {
	walks, err := s.walks.Counted(ctx, user.ID)
	if err != nil {
		return Summary{}, err
	}
	today := walk.LocalDate(s.now(), loc)
	standing, err := s.standings.Standing(ctx, user, walk.StartOfMonth(today))
	if err != nil {
		return Summary{}, fmt.Errorf("ranking row: %w", err)
	}
	return Build(user, walks, standing, today, loc), nil
}
