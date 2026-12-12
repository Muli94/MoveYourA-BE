// Package app is the composition root: it builds every dependency from the configuration,
// wires them together and runs the server until the context ends.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muli94/moveyoura-api/internal/adapter/devauth"
	httpadapter "github.com/Muli94/moveyoura-api/internal/adapter/http"
	"github.com/Muli94/moveyoura-api/internal/adapter/ors"
	pgadapter "github.com/Muli94/moveyoura-api/internal/adapter/postgres"
	"github.com/Muli94/moveyoura-api/internal/adapter/quota"
	"github.com/Muli94/moveyoura-api/internal/config"
	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/domain/loop"
	"github.com/Muli94/moveyoura-api/internal/domain/profile"
	"github.com/Muli94/moveyoura-api/internal/domain/ranking"
	"github.com/Muli94/moveyoura-api/internal/domain/usage"
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
	"github.com/Muli94/moveyoura-api/internal/platform/httpserver"
	"github.com/Muli94/moveyoura-api/internal/platform/logger"
	"github.com/Muli94/moveyoura-api/internal/platform/postgres"
	"github.com/Muli94/moveyoura-api/internal/platform/ratelimit"
)

// App is the running server and what it must close.
type App struct {
	cfg    config.Config
	log    *slog.Logger
	pool   *pgxpool.Pool
	server *http.Server
}

// New connects to the database and builds the server. It fails when the database is unreachable.
func New(ctx context.Context, cfg config.Config, version string) (*App, error) {
	log := logger.New(os.Stdout, cfg.LogFormat, cfg.LogLevel).With("version", version)

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL, int32(cfg.DatabaseMaxConns)) //nolint:gosec // config bounds it to [1, 1000]
	if err != nil {
		return nil, err
	}

	usageService := usage.NewService(pgadapter.NewUsageRepository(pool), time.Now)
	provider := quota.NewProvider(
		ors.NewClient(cfg.ORSBaseURL, cfg.ORSAPIKey, ors.WithTimeout(cfg.ORSTimeout), ors.WithRoundTripPoints(cfg.RoundTripPoints)),
		ratelimit.NewGovernor(cfg.UpstreamPerMinute, cfg.UpstreamPerDay, cfg.BreakerCooldown, time.Now),
	)
	limits := loop.Limits{MinDistanceMeters: cfg.MinDistanceMeters, MaxDistanceMeters: cfg.MaxDistanceMeters}
	loopService := loop.NewService(provider, usageService, limits, time.Now, log)

	walkService := walk.NewService(pgadapter.NewWalkRepository(pool), postgres.NewTxManager(pool), time.Now)
	rankingService := ranking.NewService(pgadapter.NewRankingRepository(pool), time.Now)
	accountService := account.NewService(pgadapter.NewAccountRepository(pool), time.Now)

	router := httpadapter.NewRouter(httpadapter.Deps{
		Loops:          loopService,
		Usage:          usageService,
		Walks:          walkService,
		Profiles:       profile.NewService(walkService, rankingService, time.Now),
		Rankings:       rankingService,
		Auth:           authenticator(cfg.AuthMode, accountService, log),
		Clients:        ratelimit.NewClientLimiter(cfg.ClientPerMinute, time.Minute, time.Now),
		Walkers:        ratelimit.NewClientLimiter(cfg.WalksPerMinute, time.Minute, time.Now),
		Readers:        ratelimit.NewClientLimiter(cfg.RankingPerMinute, time.Minute, time.Now),
		Now:            time.Now,
		Database:       pool,
		Logger:         log,
		RequestTimeout: cfg.RequestTimeout(),
	})
	server := httpserver.New(router,
		httpserver.WithAddr(":"+strconv.Itoa(cfg.Port)),
		httpserver.WithWriteTimeout(cfg.RequestTimeout()+5*time.Second),
	)
	return &App{cfg: cfg, log: log, pool: pool, server: server}, nil
}

// authenticator picks the sign-in for mode; the provider (the app's D1) is not chosen yet.
func authenticator(mode config.AuthMode, accounts *account.Service, log *slog.Logger) httpadapter.Authenticator {
	if mode == config.AuthModeDev {
		log.Warn("AUTH_MODE=dev: anyone can sign in as anyone; never expose this server")
		return devauth.New(accounts, time.Now)
	}
	return signInDisabled{}
}

// signInDisabled signs nobody in.
type signInDisabled struct{}

func (signInDisabled) Authenticate(context.Context, string) (account.User, error) {
	return account.User{}, account.ErrUnauthenticated
}

// Run serves until ctx ends, then drains requests and closes the pool, in the reverse order of New.
func (a *App) Run(ctx context.Context) error {
	defer a.pool.Close()

	serveErr := make(chan error, 1)
	go func() {
		a.log.Info("listening", "addr", a.server.Addr, "ors", a.cfg.ORSBaseURL)
		serveErr <- a.server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	a.log.Info("shutting down", "timeout", a.cfg.ShutdownTimeout.String())
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.cfg.ShutdownTimeout)
	defer cancel()
	if err := a.server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown: %w", err)
	}
	a.log.Info("stopped")
	return nil
}
