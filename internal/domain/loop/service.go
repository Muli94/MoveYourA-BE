package loop

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Muli94/moveyoura-api/internal/domain/usage"
)

// RouteProvider computes one walking round trip. Implementations return the errors of this package.
type RouteProvider interface {
	RoundTrip(ctx context.Context, req Request) (Route, error)
}

// AttemptRecorder keeps the ledger of routing attempts; *usage.Service implements it.
type AttemptRecorder interface {
	Record(ctx context.Context, a usage.Attempt) error
}

// recordTimeout bounds writing the ledger after the answer is known, also when the client is gone.
const recordTimeout = 2 * time.Second

// Service generates loops.
type Service struct {
	provider RouteProvider
	recorder AttemptRecorder
	limits   Limits
	now      func() time.Time
	log      *slog.Logger
}

// NewService returns a Service. now is the clock; production passes time.Now.
func NewService(provider RouteProvider, recorder AttemptRecorder, limits Limits, now func() time.Time, log *slog.Logger) *Service {
	return &Service{provider: provider, recorder: recorder, limits: limits, now: now, log: log}
}

// Generate validates req, asks the provider for a loop and records the attempt.
// An invalid request is not recorded: it never reached routing.
func (s *Service) Generate(ctx context.Context, req Request) (Route, error) {
	if err := req.Validate(s.limits); err != nil {
		return Route{}, err
	}
	started := s.now()
	route, err := s.provider.RoundTrip(ctx, req)
	s.record(ctx, req.DistanceMeters, outcomeOf(err), started)
	return route, err
}

// record never fails the request: a lost ledger row must not cost the user their loop.
func (s *Service) record(ctx context.Context, distance int, outcome usage.Outcome, started time.Time) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	attempt := usage.Attempt{At: started, DistanceMeters: distance, Outcome: outcome, Duration: s.now().Sub(started)}
	if err := s.recorder.Record(ctx, attempt); err != nil {
		s.log.WarnContext(ctx, "routing attempt not recorded", "outcome", string(outcome), "error", err)
	}
}

func outcomeOf(err error) usage.Outcome {
	switch {
	case err == nil:
		return usage.OutcomeServed
	case errors.Is(err, context.Canceled):
		return usage.OutcomeCanceled
	case errors.Is(err, ErrNoRoute):
		return usage.OutcomeNoRoute
	case errors.Is(err, ErrDistanceTooLarge):
		return usage.OutcomeDistanceTooLarge
	case errors.Is(err, ErrRateLimited):
		return usage.OutcomeRateLimited
	case errors.Is(err, ErrQuotaExhausted), errors.Is(err, ErrAccessDenied):
		return usage.OutcomeQuotaExhausted
	case errors.Is(err, ErrProviderTimeout), errors.Is(err, context.DeadlineExceeded):
		return usage.OutcomeUpstreamTimeout
	default:
		return usage.OutcomeUpstreamUnavailable
	}
}
