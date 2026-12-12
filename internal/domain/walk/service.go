package walk

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Repository stores walks and the monthly totals the ranking reads.
type Repository interface {
	// Insert stores w. When the user already has a walk with w.ClientWalkID, it stores nothing and returns that walk
	// with created false.
	Insert(ctx context.Context, w Walk) (stored Walk, created bool, err error)
	// CountCountedOn counts the user's counted walks on a local date.
	CountCountedOn(ctx context.Context, userID uuid.UUID, date time.Time) (int, error)
	// AddToMonth adds one walk's distance to the user's total for month; at is when the total grew.
	AddToMonth(ctx context.Context, userID uuid.UUID, month time.Time, meters int, at time.Time) error
	// ListCounted returns every counted walk of the user, oldest first.
	ListCounted(ctx context.Context, userID uuid.UUID) ([]Counted, error)
}

// TxManager runs a function inside one transaction.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// Recorded is the answer to an upload.
type Recorded struct {
	Walk Walk
	// Created is false when the walk had been uploaded before and this is the stored one.
	Created bool
}

// Service records walks.
type Service struct {
	repo Repository
	tx   TxManager
	now  func() time.Time
}

// NewService returns a Service. now is the clock; production passes time.Now.
func NewService(repo Repository, tx TxManager, now func() time.Time) *Service {
	return &Service{repo: repo, tx: tx, now: now}
}

// Record validates and stores one walk of userID, decides whether it counts and adds a counted walk to its month.
// An upload is idempotent on ClientWalkID: a repeat changes nothing and returns the stored walk.
func (s *Service) Record(ctx context.Context, userID uuid.UUID, in Input) (Recorded, error) {
	if err := in.Validate(); err != nil {
		return Recorded{}, err
	}
	loc, err := LoadTimeZone(in.TimeZone)
	if err != nil {
		return Recorded{}, err
	}
	now := s.now().UTC()
	w := Walk{
		Input:          in,
		UserID:         userID,
		LocalStartDate: LocalDate(in.StartedAt, loc),
		RecordedAt:     now,
	}
	w.StartedAt, w.EndedAt = in.StartedAt.UTC(), in.EndedAt.UTC()

	var out Recorded
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var txErr error
		out, txErr = s.store(ctx, w, now)
		return txErr
	})
	if err != nil {
		return Recorded{}, err
	}
	return out, nil
}

// store assesses w against the user's other walks that day, stores it and adds a ranked walk to its month.
// It runs inside one transaction, so the walk and its month change together.
func (s *Service) store(ctx context.Context, w Walk, now time.Time) (Recorded, error) {
	countedToday, err := s.repo.CountCountedOn(ctx, w.UserID, w.LocalStartDate)
	if err != nil {
		return Recorded{}, fmt.Errorf("count walks on %s: %w", w.LocalStartDate.Format(time.DateOnly), err)
	}
	w.Status, w.FlagReason = Assess(w.Input, now, countedToday)
	w.Ranked = ranked(w.Status, w.EndedAt, now)

	stored, created, err := s.repo.Insert(ctx, w)
	if err != nil {
		return Recorded{}, fmt.Errorf("insert walk: %w", err)
	}
	if created && stored.Ranked {
		if err := s.repo.AddToMonth(ctx, w.UserID, stored.Month(), stored.DistanceMeters, now); err != nil {
			return Recorded{}, fmt.Errorf("add walk to its month: %w", err)
		}
	}
	return Recorded{Walk: stored, Created: created}, nil
}

// Counted returns every counted walk of userID, oldest first.
func (s *Service) Counted(ctx context.Context, userID uuid.UUID) ([]Counted, error) {
	walks, err := s.repo.ListCounted(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list counted walks: %w", err)
	}
	return walks, nil
}
