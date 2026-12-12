// Package http is the HTTP adapter: routes, request and response DTOs, middleware,
// and the one place where domain errors become status codes (errors.go).
package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/Muli94/MoveYourA-BE/internal/domain/loop"
	"github.com/Muli94/MoveYourA-BE/internal/domain/usage"
	"github.com/Muli94/MoveYourA-BE/internal/platform/ratelimit"
)

// LoopGenerator generates one loop; *loop.Service implements it.
type LoopGenerator interface {
	Generate(ctx context.Context, req loop.Request) (loop.Route, error)
}

// UsageReporter summarises routing attempts; *usage.Service implements it.
type UsageReporter interface {
	Daily(ctx context.Context, day time.Time) (usage.DailySummary, error)
}

// Pinger reports whether a dependency the server needs is reachable; *pgxpool.Pool implements it.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are what the routes need. Every field is required.
type Deps struct {
	Loops    LoopGenerator
	Usage    UsageReporter
	Walks    WalkRecorder
	Profiles ProfileReader
	Rankings RankingReader
	Auth     Authenticator
	// Clients limits loop requests per address, Walkers walk uploads per user, Readers ranking reads per address.
	Clients        *ratelimit.ClientLimiter
	Walkers        *ratelimit.ClientLimiter
	Readers        *ratelimit.ClientLimiter
	Now            func() time.Time
	Database       Pinger
	Logger         *slog.Logger
	RequestTimeout time.Duration
}

// NewRouter returns the server's handler with every route and middleware.
func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.Handle("GET /readyz", readyz(d.Database))
	mux.Handle("POST /walks/loop", clientLimit(d.Clients, &loopHandler{loops: d.Loops, log: d.Logger}))
	mux.Handle("GET /usage/daily", &usageHandler{usage: d.Usage, now: d.Now, log: d.Logger})
	mux.Handle("POST /walks", requireUser(d.Auth, d.Logger, userLimit(d.Walkers, &walksHandler{walks: d.Walks, log: d.Logger})))
	mux.Handle("GET /me/profile", requireUser(d.Auth, d.Logger, &profileHandler{profiles: d.Profiles, log: d.Logger}))
	mux.Handle("GET /rankings/monthly", clientLimit(d.Readers, optionalUser(d.Auth, d.Logger, &rankingsHandler{rankings: d.Rankings, now: d.Now, log: d.Logger})))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, &apiError{status: http.StatusNotFound, code: codeNotFound, message: "no such route"})
	})

	var h http.Handler = mux
	h = timeout(d.RequestTimeout, h)
	h = recoverer(d.Logger, h)
	h = accessLog(d.Logger, h)
	h = requestID(h)
	return h
}
