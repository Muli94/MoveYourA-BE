// Package quota guards a loop.RouteProvider with the shared upstream budget: it decorates the provider,
// so neither the domain nor the openrouteservice client knows the budget exists.
package quota

import (
	"context"
	"errors"
	"fmt"

	"github.com/Muli94/moveyoura-api/internal/domain/loop"
	"github.com/Muli94/moveyoura-api/internal/platform/ratelimit"
)

// Provider spends one unit of the budget per call and opens the breaker when the upstream refuses access.
type Provider struct {
	next     loop.RouteProvider
	governor *ratelimit.Governor
}

// NewProvider wraps next with governor.
func NewProvider(next loop.RouteProvider, governor *ratelimit.Governor) *Provider {
	return &Provider{next: next, governor: governor}
}

// RoundTrip calls the wrapped provider when the budget allows it.
func (p *Provider) RoundTrip(ctx context.Context, req loop.Request) (loop.Route, error) {
	if d, ok := p.governor.Acquire(); !ok {
		return loop.Route{}, denialError(d)
	}
	route, err := p.next.RoundTrip(ctx, req)
	if errors.Is(err, loop.ErrAccessDenied) {
		p.governor.Trip()
		// A spent quota and a rejected key both answer 403; the wrapped upstream message tells them apart.
		return loop.Route{}, fmt.Errorf("%w, breaker open: %w", loop.ErrQuotaExhausted, err)
	}
	return route, err
}

func denialError(d ratelimit.Denial) error {
	if d.Reason == ratelimit.ReasonMinute {
		return &loop.RetryError{Err: fmt.Errorf("%w: upstream minute budget", loop.ErrRateLimited), After: d.RetryAfter}
	}
	return &loop.RetryError{Err: fmt.Errorf("%w: upstream budget or breaker", loop.ErrQuotaExhausted), After: d.RetryAfter}
}
