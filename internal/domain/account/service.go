package account

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Repository stores users.
type Repository interface {
	// Provision creates u, or refreshes ProUntil of the user with u.ID and keeps the rest; it returns the stored user.
	Provision(ctx context.Context, u User) (User, error)
}

// Service manages accounts.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService returns a Service on repo. now is the clock; production passes time.Now.
func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// Provision makes sure the user with id exists, as a sign-in does, and sets when their Pro ends.
// displayName is used only when the user is created.
func (s *Service) Provision(ctx context.Context, id uuid.UUID, displayName string, proUntil *time.Time) (User, error) {
	if id == uuid.Nil {
		return User{}, fmt.Errorf("%w: no id", ErrInvalidUser)
	}
	name, err := NormalizeDisplayName(displayName)
	if err != nil {
		return User{}, err
	}
	u, err := s.repo.Provision(ctx, User{
		ID:               id,
		DisplayName:      name,
		CreatedAt:        s.now().UTC(),
		WeeklyGoalMeters: DefaultWeeklyGoalMeters,
		ProUntil:         proUntil,
	})
	if err != nil {
		return User{}, fmt.Errorf("provision user: %w", err)
	}
	return u, nil
}
