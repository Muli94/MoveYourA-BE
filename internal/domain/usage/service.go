package usage

import (
	"context"
	"fmt"
	"time"
)

// Repository stores attempts.
type Repository interface {
	Save(ctx context.Context, a Attempt) error
	// CountByOutcome counts the attempts in [from, to).
	CountByOutcome(ctx context.Context, from, to time.Time) (map[Outcome]int, error)
}

// Service records attempts and summarises them.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService returns a Service on repo. now is the clock; production passes time.Now.
func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// Record stores one attempt.
func (s *Service) Record(ctx context.Context, a Attempt) error {
	if _, err := NewAttempt(a.At, a.DistanceMeters, a.Outcome, a.Duration); err != nil {
		return err
	}
	if err := s.repo.Save(ctx, a); err != nil {
		return fmt.Errorf("save attempt: %w", err)
	}
	return nil
}

// Daily summarises the UTC day that day falls on. Today is allowed and still growing.
func (s *Service) Daily(ctx context.Context, day time.Time) (DailySummary, error) {
	start := StartOfDay(day)
	if start.After(s.now()) {
		return DailySummary{}, ErrFutureDay
	}
	counts, err := s.repo.CountByOutcome(ctx, start, start.AddDate(0, 0, 1))
	if err != nil {
		return DailySummary{}, fmt.Errorf("count attempts on %s: %w", start.Format(time.DateOnly), err)
	}
	return newDailySummary(start, counts), nil
}
