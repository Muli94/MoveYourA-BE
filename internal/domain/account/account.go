// Package account is a walker's account: the name the ranking shows, the weekly goal and whether they have Pro.
// Who the caller is comes from a sign-in adapter; this package never sees a token.
package account

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Display name limits: the ranking shows the name to everyone (D19), so it stays short.
const (
	MinDisplayNameRunes = 2
	MaxDisplayNameRunes = 30
)

// DefaultWeeklyGoalMeters is the goal everyone has for now (D16); it is stored per user so it can become a setting.
const DefaultWeeklyGoalMeters = 15_000

var (
	// ErrUnauthenticated means the caller is not signed in, or their token is not valid.
	ErrUnauthenticated = errors.New("account: not signed in")
	// ErrInvalidUser means a user broke an invariant; it is a bug in the caller.
	ErrInvalidUser = errors.New("account: invalid user")
)

// User is a signed-in walker.
type User struct {
	ID               uuid.UUID
	DisplayName      string
	CreatedAt        time.Time
	WeeklyGoalMeters int
	// ProUntil is when the Pro subscription ends; nil when the user never had it.
	ProUntil *time.Time
}

// IsPro reports whether the user has Pro at now.
func (u User) IsPro(now time.Time) bool {
	return u.ProUntil != nil && u.ProUntil.After(now)
}

// NormalizeDisplayName collapses whitespace in a display name and checks its length.
// The profanity filter and renaming a reported name are not built yet (docs/adr/0003-profile-and-ranking.md).
func NormalizeDisplayName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if n := utf8.RuneCountInString(name); n < MinDisplayNameRunes || n > MaxDisplayNameRunes {
		return "", fmt.Errorf("%w: display name must have %d to %d characters", ErrInvalidUser, MinDisplayNameRunes, MaxDisplayNameRunes)
	}
	return name, nil
}
