//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muli94/moveyoura-api/internal/platform/postgres"
	"github.com/Muli94/moveyoura-api/internal/platform/postgres/postgrestest"
)

func count(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM tx_probe").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func insert(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := postgres.Executor(ctx, pool).Exec(ctx, "INSERT INTO tx_probe DEFAULT VALUES")
	return err
}

func TestWithinTx(t *testing.T) {
	pool := postgrestest.Start(t)
	if _, err := pool.Exec(context.Background(), "CREATE TABLE tx_probe (id serial PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	tx := postgres.NewTxManager(pool)
	errBoom := errors.New("boom")

	tests := []struct {
		name      string
		fn        func(ctx context.Context) error
		wantErr   error
		wantPanic bool
		wantRows  int
	}{
		{"commits on success", func(ctx context.Context) error {
			if err := insert(ctx, pool); err != nil {
				return err
			}
			return insert(ctx, pool)
		}, nil, false, 2},
		{"rolls back on error", func(ctx context.Context) error {
			_ = insert(ctx, pool)
			return errBoom
		}, errBoom, false, 0},
		{"rolls back on panic", func(ctx context.Context) error {
			_ = insert(ctx, pool)
			panic("boom")
		}, nil, true, 0},
		{"nested call joins the outer transaction", func(ctx context.Context) error {
			_ = tx.WithinTx(ctx, func(ctx context.Context) error { return insert(ctx, pool) })
			return errBoom
		}, errBoom, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := pool.Exec(context.Background(), "TRUNCATE tx_probe"); err != nil {
				t.Fatal(err)
			}

			func() {
				defer func() {
					if p := recover(); (p != nil) != tt.wantPanic {
						t.Fatalf("panic %v, want panic %v", p, tt.wantPanic)
					}
				}()
				if err := tx.WithinTx(context.Background(), tt.fn); !errors.Is(err, tt.wantErr) {
					t.Fatalf("err %v, want %v", err, tt.wantErr)
				}
			}()

			if got := count(t, pool); got != tt.wantRows {
				t.Fatalf("%d rows, want %d", got, tt.wantRows)
			}
		})
	}
}
