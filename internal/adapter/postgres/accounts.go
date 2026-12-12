package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muli94/moveyoura-api/internal/adapter/postgres/sqlcgen"
	"github.com/Muli94/moveyoura-api/internal/domain/account"
	"github.com/Muli94/moveyoura-api/internal/platform/postgres"
)

// AccountRepository stores users in users. It implements account.Repository.
type AccountRepository struct {
	pool *pgxpool.Pool
}

// NewAccountRepository returns a repository on pool.
func NewAccountRepository(pool *pgxpool.Pool) *AccountRepository {
	return &AccountRepository{pool: pool}
}

// Provision creates the user or refreshes their Pro, and returns the stored user.
func (r *AccountRepository) Provision(ctx context.Context, u account.User) (account.User, error) {
	row, err := sqlcgen.New(postgres.Executor(ctx, r.pool)).ProvisionUser(ctx, sqlcgen.ProvisionUserParams{
		ID:          u.ID,
		DisplayName: u.DisplayName,
		CreatedAt:   u.CreatedAt,
		WeeklyGoalM: clampInt32(int64(u.WeeklyGoalMeters)),
		ProUntil:    u.ProUntil,
	})
	if err != nil {
		return account.User{}, fmt.Errorf("provision user: %w", err)
	}
	return account.User{
		ID:               row.ID,
		DisplayName:      row.DisplayName,
		CreatedAt:        row.CreatedAt,
		WeeklyGoalMeters: int(row.WeeklyGoalM),
		ProUntil:         row.ProUntil,
	}, nil
}
