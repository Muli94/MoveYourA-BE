// Package postgres implements the domain repositories on PostgreSQL with sqlc-generated queries.
package postgres

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muli94/moveyoura-api/internal/adapter/postgres/sqlcgen"
	"github.com/Muli94/moveyoura-api/internal/domain/usage"
	"github.com/Muli94/moveyoura-api/internal/platform/postgres"
)

// UsageRepository stores routing attempts in routing_attempts. It implements usage.Repository.
type UsageRepository struct {
	pool *pgxpool.Pool
}

// NewUsageRepository returns a repository on pool.
func NewUsageRepository(pool *pgxpool.Pool) *UsageRepository {
	return &UsageRepository{pool: pool}
}

func (r *UsageRepository) queries(ctx context.Context) *sqlcgen.Queries {
	return sqlcgen.New(postgres.Executor(ctx, r.pool))
}

// Save inserts one attempt.
func (r *UsageRepository) Save(ctx context.Context, a usage.Attempt) error {
	err := r.queries(ctx).InsertRoutingAttempt(ctx, sqlcgen.InsertRoutingAttemptParams{
		OccurredAt:     a.At,
		DistanceMeters: clampInt32(int64(a.DistanceMeters)),
		Outcome:        string(a.Outcome),
		DurationMs:     clampInt32(a.Duration.Milliseconds()),
	})
	if err != nil {
		return fmt.Errorf("insert routing attempt: %w", err)
	}
	return nil
}

// CountByOutcome counts the attempts in [from, to).
func (r *UsageRepository) CountByOutcome(ctx context.Context, from, to time.Time) (map[usage.Outcome]int, error) {
	rows, err := r.queries(ctx).CountRoutingAttemptsByOutcome(ctx, sqlcgen.CountRoutingAttemptsByOutcomeParams{FromTime: from, ToTime: to})
	if err != nil {
		return nil, fmt.Errorf("count routing attempts: %w", err)
	}
	counts := make(map[usage.Outcome]int, len(rows))
	for _, row := range rows {
		counts[usage.Outcome(row.Outcome)] = int(row.Attempts)
	}
	return counts, nil
}

// clampInt32 keeps a value inside the integer column; the domain already bounds distances far below it.
func clampInt32(n int64) int32 {
	return int32(max(math.MinInt32, min(math.MaxInt32, n))) //nolint:gosec // bounded on the line itself
}
