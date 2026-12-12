package usage

import "errors"

var (
	// ErrInvalidAttempt means an attempt broke an invariant; it is a bug in the caller.
	ErrInvalidAttempt = errors.New("usage: invalid attempt")
	// ErrFutureDay means a summary was asked for a day that has not started.
	ErrFutureDay = errors.New("usage: day is in the future")
)
