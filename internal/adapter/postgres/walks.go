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
	"github.com/Muli94/moveyoura-api/internal/domain/walk"
	"github.com/Muli94/moveyoura-api/internal/platform/postgres"
)

// WalkRepository stores walks and monthly totals. It implements walk.Repository.
type WalkRepository struct {
	pool *pgxpool.Pool
}

// NewWalkRepository returns a repository on pool.
func NewWalkRepository(pool *pgxpool.Pool) *WalkRepository {
	return &WalkRepository{pool: pool}
}

func (r *WalkRepository) queries(ctx context.Context) *sqlcgen.Queries {
	return sqlcgen.New(postgres.Executor(ctx, r.pool))
}

// Insert stores w, or returns the walk the user already uploaded with the same client ID.
func (r *WalkRepository) Insert(ctx context.Context, w walk.Walk) (walk.Walk, bool, error) {
	var reason *string
	if w.FlagReason != "" {
		s := string(w.FlagReason)
		reason = &s
	}
	q := r.queries(ctx)
	row, err := q.InsertWalk(ctx, sqlcgen.InsertWalkParams{
		UserID:             w.UserID,
		ClientWalkID:       w.ClientWalkID,
		StartedAt:          w.StartedAt,
		EndedAt:            w.EndedAt,
		TimeZone:           w.TimeZone,
		LocalStartDate:     w.LocalStartDate,
		DistanceM:          clampInt32(int64(w.DistanceMeters)),
		DurationS:          clampInt32(int64(w.DurationSeconds)),
		Outcome:            string(w.Outcome),
		RequestedDistanceM: clampInt32(int64(w.RequestedDistanceMeters)),
		RouteDistanceM:     clampInt32(int64(w.RouteDistanceMeters)),
		Status:             string(w.Status),
		FlagReason:         reason,
		Ranked:             w.Ranked,
		RecordedAt:         w.RecordedAt,
	})
	if err == nil {
		return toWalk(row), true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return walk.Walk{}, false, fmt.Errorf("insert walk: %w", err)
	}
	existing, err := q.GetWalkByClientID(ctx, sqlcgen.GetWalkByClientIDParams{UserID: w.UserID, ClientWalkID: w.ClientWalkID})
	if err != nil {
		return walk.Walk{}, false, fmt.Errorf("read uploaded walk: %w", err)
	}
	return toWalk(existing), false, nil
}

// CountCountedOn counts the user's counted walks on a local date.
func (r *WalkRepository) CountCountedOn(ctx context.Context, userID uuid.UUID, date time.Time) (int, error) {
	n, err := r.queries(ctx).CountCountedWalksOnDate(ctx, sqlcgen.CountCountedWalksOnDateParams{UserID: userID, LocalStartDate: date})
	if err != nil {
		return 0, fmt.Errorf("count walks on date: %w", err)
	}
	return int(n), nil
}

// AddToMonth adds one walk to the user's monthly total.
func (r *WalkRepository) AddToMonth(ctx context.Context, userID uuid.UUID, month time.Time, meters int, at time.Time) error {
	err := r.queries(ctx).AddToMonthlyTotal(ctx, sqlcgen.AddToMonthlyTotalParams{
		UserID:    userID,
		Month:     month,
		DistanceM: clampInt32(int64(meters)),
		ReachedAt: at,
	})
	if err != nil {
		return fmt.Errorf("add to monthly total: %w", err)
	}
	return nil
}

// ListCounted returns the user's counted walks, oldest first.
func (r *WalkRepository) ListCounted(ctx context.Context, userID uuid.UUID) ([]walk.Counted, error) {
	rows, err := r.queries(ctx).ListCountedWalks(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list counted walks: %w", err)
	}
	walks := make([]walk.Counted, len(rows))
	for i, row := range rows {
		walks[i] = walk.Counted{LocalStartDate: row.LocalStartDate, DistanceMeters: int(row.DistanceM), DurationSeconds: int(row.DurationS)}
	}
	return walks, nil
}

func toWalk(row sqlcgen.Walk) walk.Walk {
	w := walk.Walk{
		Input: walk.Input{
			ClientWalkID:            row.ClientWalkID,
			StartedAt:               row.StartedAt.UTC(),
			EndedAt:                 row.EndedAt.UTC(),
			TimeZone:                row.TimeZone,
			DistanceMeters:          int(row.DistanceM),
			DurationSeconds:         int(row.DurationS),
			Outcome:                 walk.Outcome(row.Outcome),
			RequestedDistanceMeters: int(row.RequestedDistanceM),
			RouteDistanceMeters:     int(row.RouteDistanceM),
		},
		ID:             row.ID,
		UserID:         row.UserID,
		LocalStartDate: row.LocalStartDate,
		Status:         walk.Status(row.Status),
		Ranked:         row.Ranked,
		RecordedAt:     row.RecordedAt.UTC(),
	}
	if row.FlagReason != nil {
		w.FlagReason = walk.FlagReason(*row.FlagReason)
	}
	return w
}
