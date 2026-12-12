// Package devauth signs a walker in from a development token until the sign-in provider (the app's D1) is chosen.
//
// A token is "dev:<uuid>" or "dev:<uuid>:pro". The first use creates the user with that id; ":pro" gives them Pro for
// ProDays from now, and a token without it takes Pro away. It trusts the caller completely, so it is enabled only by
// AUTH_MODE=dev and must never run on a server reachable from the internet (docs/adr/0003-profile-and-ranking.md).
package devauth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
)

// ProDays is how long a ":pro" token's Pro lasts from the request.
const ProDays = 30

const (
	prefix = "dev:"
	proTag = ":pro"
)

// Provisioner creates or refreshes a user; *account.Service implements it.
type Provisioner interface {
	Provision(ctx context.Context, id uuid.UUID, displayName string, proUntil *time.Time) (account.User, error)
}

// Authenticator turns a development token into a user.
type Authenticator struct {
	accounts Provisioner
	now      func() time.Time
}

// New returns an Authenticator. now is the clock; production passes time.Now.
func New(accounts Provisioner, now func() time.Time) *Authenticator {
	return &Authenticator{accounts: accounts, now: now}
}

// Authenticate returns the user the token names, or account.ErrUnauthenticated for a token that is not a dev token.
func (a *Authenticator) Authenticate(ctx context.Context, token string) (account.User, error) {
	rest, ok := strings.CutPrefix(token, prefix)
	if !ok {
		return account.User{}, account.ErrUnauthenticated
	}
	rest, pro := strings.CutSuffix(rest, proTag)
	id, err := uuid.Parse(rest)
	if err != nil || id == uuid.Nil {
		return account.User{}, account.ErrUnauthenticated
	}
	var proUntil *time.Time
	if pro {
		until := a.now().UTC().AddDate(0, 0, ProDays)
		proUntil = &until
	}
	u, err := a.accounts.Provision(ctx, id, "Walker "+id.String()[:6], proUntil)
	if err != nil {
		return account.User{}, fmt.Errorf("dev sign-in: %w", err)
	}
	return u, nil
}
