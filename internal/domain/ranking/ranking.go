// Package ranking is the public monthly ranking of walked distance. Only Pro members with a distance above 0 in the
// month are ranked (D19); anyone may read it, signed in or not.
package ranking

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
)

// Page sizes. The app shows the top 50 (its RANKING_LIST_LENGTH).
const (
	DefaultPageSize = 50
	MaxPageSize     = 100
)

// ErrInvalidPage means a negative offset or a page size outside [1, MaxPageSize].
var ErrInvalidPage = errors.New("ranking: invalid page")

// Viewer is what the caller is to the ranking; the app picks its bottom bar from it.
type Viewer string

// Viewers.
const (
	ViewerAnonymous Viewer = "anonymous"
	ViewerFree      Viewer = "free"
	ViewerPro       Viewer = "pro"
)

// Entry is one ranked member.
type Entry struct {
	UserID         uuid.UUID
	DisplayName    string
	Place          int
	DistanceMeters int
}

// Standing is one member's row and the size of the month's ranking.
type Standing struct {
	Month       time.Time
	Entry       Entry
	RankedCount int
}

// Repository reads the ranking. proAt is the instant Pro is checked at: a member is ranked while Pro lasts past it.
// Places are competition ranks: equal distances share a place and the next one skips (1, 2, 2, 4).
// Within a tie, whoever reached the distance first comes first.
type Repository interface {
	Count(ctx context.Context, month, proAt time.Time) (int, error)
	Page(ctx context.Context, month, proAt time.Time, offset, limit int) ([]Entry, error)
	// Position returns the user's entry, and false when the user is not ranked in month.
	Position(ctx context.Context, month, proAt time.Time, userID uuid.UUID) (Entry, bool, error)
}

// Query asks for one page of a month.
type Query struct {
	// Month is the first day of the month, a calendar date at midnight UTC.
	Month  time.Time
	Offset int
	Limit  int
	// Caller is the signed-in user, nil for an anonymous caller.
	Caller *account.User
}

// Board is one page of a month's ranking, as the caller sees it.
type Board struct {
	Month       time.Time
	RankedCount int
	Entries     []Entry
	// Current is the caller's own row, also when it is outside the page; only for a Pro caller who is ranked.
	Current *Entry
	// NextOffset is where the next page starts; 0 when this is the last page.
	NextOffset int
	Viewer     Viewer
}

// Service reads rankings.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService returns a Service on repo. now is the clock; production passes time.Now.
func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// Monthly returns one page of a month's ranking.
func (s *Service) Monthly(ctx context.Context, q Query) (Board, error) {
	if q.Offset < 0 || q.Limit < 1 || q.Limit > MaxPageSize {
		return Board{}, fmt.Errorf("%w: offset %d, limit %d", ErrInvalidPage, q.Offset, q.Limit)
	}
	now := s.now()
	count, err := s.repo.Count(ctx, q.Month, now)
	if err != nil {
		return Board{}, fmt.Errorf("count ranked members: %w", err)
	}
	entries, err := s.repo.Page(ctx, q.Month, now, q.Offset, q.Limit)
	if err != nil {
		return Board{}, fmt.Errorf("read ranking page: %w", err)
	}
	b := Board{Month: q.Month, RankedCount: count, Entries: entries, Viewer: viewerOf(q.Caller, now)}
	if next := q.Offset + len(entries); len(entries) == q.Limit && next < count {
		b.NextOffset = next
	}
	if b.Viewer != ViewerPro {
		return b, nil
	}
	own, ranked, err := s.repo.Position(ctx, q.Month, now, q.Caller.ID)
	if err != nil {
		return Board{}, fmt.Errorf("read own position: %w", err)
	}
	if ranked {
		b.Current = &own
	}
	return b, nil
}

// Standing returns the user's row in month, or nil when the user is not ranked there.
func (s *Service) Standing(ctx context.Context, user account.User, month time.Time) (*Standing, error) {
	now := s.now()
	if !user.IsPro(now) {
		return nil, nil
	}
	own, ranked, err := s.repo.Position(ctx, month, now, user.ID)
	if err != nil {
		return nil, fmt.Errorf("read own position: %w", err)
	}
	if !ranked {
		return nil, nil
	}
	count, err := s.repo.Count(ctx, month, now)
	if err != nil {
		return nil, fmt.Errorf("count ranked members: %w", err)
	}
	return &Standing{Month: month, Entry: own, RankedCount: count}, nil
}

func viewerOf(caller *account.User, now time.Time) Viewer {
	switch {
	case caller == nil:
		return ViewerAnonymous
	case caller.IsPro(now):
		return ViewerPro
	default:
		return ViewerFree
	}
}
