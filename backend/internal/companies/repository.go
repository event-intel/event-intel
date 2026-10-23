package companies

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AccessChecker interface {
	HasAccess(context.Context, uuid.UUID, string) (bool, error)
}

type PostgresAccessChecker struct {
	pool *pgxpool.Pool
}

func NewPostgresAccessChecker(pool *pgxpool.Pool) *PostgresAccessChecker {
	return &PostgresAccessChecker{pool: pool}
}

func (c *PostgresAccessChecker) HasAccess(ctx context.Context, userID uuid.UUID, companyID string) (bool, error) {
	var allowed bool
	err := c.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM company_memberships
			WHERE user_id = $1 AND company_id = $2
		)`, userID, companyID).Scan(&allowed)
	return allowed, err
}
