package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
	"github.com/Muli94/moveyoura-api/internal/platform/ratelimit"
)

// timeZoneHeader carries the device's IANA time zone; "this week" and "this month" are cut in it.
const timeZoneHeader = "X-Time-Zone"

// Authenticator turns a bearer token into a user, or returns account.ErrUnauthenticated.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (account.User, error)
}

type userKey struct{}

func withUser(ctx context.Context, u account.User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// userFrom returns the signed-in user the auth middleware put in ctx.
func userFrom(ctx context.Context) (account.User, bool) {
	u, ok := ctx.Value(userKey{}).(account.User)
	return u, ok
}

func bearerToken(r *http.Request) string {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// authenticate resolves the caller. A missing or invalid token is no user, never an error.
func authenticate(ctx context.Context, auth Authenticator, r *http.Request) (*account.User, error) {
	token := bearerToken(r)
	if token == "" {
		return nil, nil
	}
	u, err := auth.Authenticate(ctx, token)
	if errors.Is(err, account.ErrUnauthenticated) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// requireUser answers 401 without a valid token. The token itself is never logged.
func requireUser(auth Authenticator, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := authenticate(r.Context(), auth, r)
		if err != nil {
			respondError(w, r, log, "sign-in failed", err)
			return
		}
		if u == nil {
			writeError(w, errUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(withUser(r.Context(), *u)))
	})
}

// optionalUser adds the user when the token is valid and goes on anonymously otherwise.
func optionalUser(auth Authenticator, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := authenticate(r.Context(), auth, r)
		if err != nil {
			respondError(w, r, log, "sign-in failed", err)
			return
		}
		if u != nil {
			r = r.WithContext(withUser(r.Context(), *u))
		}
		next.ServeHTTP(w, r)
	})
}

// userLimit caps requests per signed-in user; it runs after requireUser.
func userLimit(l *ratelimit.ClientLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := userFrom(r.Context())
		if wait, ok := l.Allow(u.ID.String()); !ok {
			writeError(w, &apiError{status: http.StatusTooManyRequests, code: codeRateLimited, message: "too many requests from this user", retryAfter: wait})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requestLocation is the time zone in X-Time-Zone, UTC when the header is absent.
func requestLocation(r *http.Request) (*time.Location, *apiError) {
	name := r.Header.Get(timeZoneHeader)
	if name == "" {
		return time.UTC, nil
	}
	loc, err := walk.LoadTimeZone(name)
	if err != nil {
		return nil, badRequest(timeZoneHeader + " must be an IANA time zone such as Europe/Warsaw")
	}
	return loc, nil
}

// respondError maps err to the contract, logs what the client cannot see, and answers unless the client is gone.
func respondError(w http.ResponseWriter, r *http.Request, log *slog.Logger, msg string, err error) {
	apiErr := toAPIError(err)
	if apiErr == errInternal {
		log.ErrorContext(r.Context(), msg, "error", err.Error())
	}
	if apiErr != nil {
		writeError(w, apiErr)
	}
}
