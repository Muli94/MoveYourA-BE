package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/loop"
	"github.com/Muli94/moveyoura-api/internal/domain/ranking"
	"github.com/Muli94/moveyoura-api/internal/domain/usage"
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
)

// Error codes of the contract (contract/README.md). The app keys its messages on them.
const (
	codeNoRoute             = "no_route"
	codeDistanceTooLarge    = "distance_too_large"
	codeRateLimited         = "rate_limited"
	codeQuotaExhausted      = "quota_exhausted"
	codeUpstreamUnavailable = "upstream_unavailable"
	codeBadRequest          = "bad_request"
	codeNotFound            = "not_found"
	codeNotReady            = "not_ready"
	codeInternal            = "internal"
	codeUnauthorized        = "unauthorized"
	codeInvalidWalk         = "invalid_walk"
)

type apiError struct {
	status     int
	code       string
	message    string
	retryAfter time.Duration
	fields     map[string]string
}

var (
	errInternal     = &apiError{status: http.StatusInternalServerError, code: codeInternal, message: "internal error"}
	errUnauthorized = &apiError{status: http.StatusUnauthorized, code: codeUnauthorized, message: "sign in first"}
)

func invalidWalk(fields map[string]string) *apiError {
	return &apiError{status: http.StatusUnprocessableEntity, code: codeInvalidWalk, message: "the walk has invalid fields", fields: fields}
}

func badRequest(message string) *apiError {
	return &apiError{status: http.StatusBadRequest, code: codeBadRequest, message: message}
}

// toAPIError maps a domain error to the contract. Nil means the client is gone and gets no answer.
// The message is for developers: it never carries upstream details.
func toAPIError(err error) *apiError {
	retry := loop.RetryAfter(err)
	if ve, ok := errors.AsType[*loop.ValidationError](err); ok {
		return badRequest(ve.Error())
	}
	if ve, ok := errors.AsType[*walk.ValidationError](err); ok {
		return invalidWalk(ve.Fields)
	}
	switch {
	case errors.Is(err, context.Canceled):
		return nil
	case errors.Is(err, loop.ErrDistanceTooLarge):
		return &apiError{status: http.StatusBadRequest, code: codeDistanceTooLarge, message: "the distance is too large for a loop"}
	case errors.Is(err, loop.ErrNoRoute):
		return &apiError{status: http.StatusUnprocessableEntity, code: codeNoRoute, message: "no walking loop found from this point"}
	case errors.Is(err, loop.ErrRateLimited):
		return &apiError{status: http.StatusTooManyRequests, code: codeRateLimited, message: "routing is busy, try again shortly", retryAfter: retry}
	case errors.Is(err, loop.ErrQuotaExhausted), errors.Is(err, loop.ErrAccessDenied):
		return &apiError{status: http.StatusServiceUnavailable, code: codeQuotaExhausted, message: "the routing quota is used up", retryAfter: retry}
	case errors.Is(err, loop.ErrProviderTimeout), errors.Is(err, context.DeadlineExceeded):
		return &apiError{status: http.StatusGatewayTimeout, code: codeUpstreamUnavailable, message: "routing timed out"}
	case errors.Is(err, loop.ErrProviderUnavailable):
		return &apiError{status: http.StatusBadGateway, code: codeUpstreamUnavailable, message: "routing is unavailable"}
	case errors.Is(err, usage.ErrFutureDay):
		return badRequest("date must not be in the future")
	case errors.Is(err, account.ErrUnauthenticated):
		return errUnauthorized
	case errors.Is(err, ranking.ErrInvalidPage):
		return badRequest("the page is out of range")
	default:
		return errInternal
	}
}
