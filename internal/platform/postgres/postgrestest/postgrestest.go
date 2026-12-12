//go:build integration

// Package postgrestest starts a throwaway PostgreSQL in Docker for integration tests and applies the migrations.
package postgrestest

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Muli94/moveyoura-api/internal/platform/postgres"
	"github.com/Muli94/moveyoura-api/migrations"
)

// Image is the PostgreSQL version of deploy/docker-compose.yml.
const Image = "postgres:18.7"

// Start runs a fresh database with every migration applied and returns a pool on it.
// The container and the pool are removed when the test ends.
func Start(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	container, err := tcpostgres.Run(ctx, Image,
		tcpostgres.WithDatabase("moveyoura"),
		tcpostgres.WithUsername("moveyoura"),
		tcpostgres.WithPassword("moveyoura"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	t.Cleanup(func() {
		if termErr := container.Terminate(context.WithoutCancel(ctx)); termErr != nil {
			t.Errorf("stop postgres: %v", termErr)
		}
	})

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	pool, err := postgres.NewPool(ctx, dsn, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	migrate(ctx, t, pool)
	return pool
}

func migrate(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	db := stdlib.OpenDBFromPool(pool)
	defer func(db *sql.DB) { _ = db.Close() }(db)

	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("goose: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
}
