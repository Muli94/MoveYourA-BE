//go:build integration

package migrations_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Muli94/moveyoura-api/internal/platform/postgres/postgrestest"
	"github.com/Muli94/moveyoura-api/migrations"
)

// Every migration must roll back cleanly and apply again.
func TestMigrationsRoundTrip(t *testing.T) {
	db := stdlib.OpenDBFromPool(postgrestest.Start(t))
	t.Cleanup(func() { _ = db.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("down to zero: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
