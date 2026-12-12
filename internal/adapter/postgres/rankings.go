package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muli94/moveyoura-api/internal/adapter/postgres/sqlcgen"
	"github.com/Muli94/moveyoura-api/internal/domain/ranking"
	"github.com/Muli94/moveyoura-api/internal/platform/postgres"
)

// RankingRepository reads rankings from monthly_totals. It implements ranking.Repository.
type RankingRepository struct {
	pool *pgxpool.Pool
}

// NewRankingRepository returns a repository on pool.
func NewRankingRepository(pool *pgxpool.Pool) *RankingRepository {
	return &RankingRepository{pool: pool}
}

func (r *RankingRepository) queries(ctx context.Context) *sqlcgen.Queries {
	return sqlcgen.New(postgres.Executor(ctx, r.pool))
}

// Count counts the members ranked in month.
func (r *RankingRepository) Count(ctx context.Context, month, proAt time.Time) (int, error) {
	n, err := r.queries(ctx).CountRanked(ctx, sqlcgen.CountRankedParams{Month: month, ProAt: proAt})
	if err != nil {
		return 0, fmt.Errorf("count ranked: %w", err)
	}
	return int(n), nil
}

// Page returns limit entries of month from offset on.
func (r *RankingRepository) Page(ctx context.Context, month, proAt time.Time, offset, limit int) ([]ranking.Entry, error) {
	rows, err := r.queries(ctx).ListRankingPage(ctx, sqlcgen.ListRankingPageParams{
		Month:     month,
		ProAt:     proAt,
		RowOffset: clampInt32(int64(offset)),
		RowLimit:  clampInt32(int64(limit)),
	})
	if err != nil {
		return nil, fmt.Errorf("list ranking page: %w", err)
	}
	entries := make([]ranking.Entry, len(rows))
	for i, row := range rows {
		entries[i] = ranking.Entry{UserID: row.UserID, DisplayName: row.DisplayName, Place: int(row.Place), DistanceMeters: int(row.DistanceM)}
	}
	return entries, nil
}

// Position returns the user's entry in month, and false when the user is not ranked there.
func (r *RankingRepository) Position(ctx context.Context, month, proAt time.Time, userID uuid.UUID) (ranking.Entry, bool, error) {
	row, err := r.queries(ctx).GetRankingPosition(ctx, sqlcgen.GetRankingPositionParams{Month: month, ProAt: proAt, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ranking.Entry{}, false, nil
	}
	if err != nil {
		return ranking.Entry{}, false, fmt.Errorf("read ranking position: %w", err)
	}
	return ranking.Entry{UserID: row.UserID, DisplayName: row.DisplayName, Place: int(row.Place), DistanceMeters: int(row.DistanceM)}, true, nil
}
