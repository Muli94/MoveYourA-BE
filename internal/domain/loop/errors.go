package loop

import (
	"errors"
	"time"
)

// Errors a RouteProvider and the Service return. Callers check them with errors.Is.
var (
	ErrDistanceTooLarge    = errors.New("loop: distance too large")
	ErrNoRoute             = errors.New("loop: no loop from this point")
	ErrRateLimited         = errors.New("loop: routing rate limited")
	ErrQuotaExhausted      = errors.New("loop: routing quota exhausted")
	ErrProviderTimeout     = errors.New("loop: routing timed out")
	ErrProviderUnavailable = errors.New("loop: routing unavailable")
	// ErrAccessDenied means the provider refused the key: a spent quota or an invalid key.
	ErrAccessDenied = errors.New("loop: routing provider refused access")
)

// ValidationError is a request that breaks a rule of Request.Validate.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string {
	return e.Field + " " + e.Reason
}

// RetryError is a temporary refusal that says when to try again.
type RetryError struct {
	Err   error
	After time.Duration
}

func (e *RetryError) Error() string {
	return e.Err.Error() + ", retry after " + e.After.String()
}

func (e *RetryError) Unwrap() error {
	return e.Err
}

// RetryAfter returns how long to wait before retrying err, or 0 when err does not say.
func RetryAfter(err error) time.Duration {
	if re, ok := errors.AsType[*RetryError](err); ok {
		return re.After
	}
	return 0
}
