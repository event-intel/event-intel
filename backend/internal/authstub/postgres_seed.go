package authstub

import (
	"context"
	"fmt"

	"github.com/event-intel/event-intel/backend/internal/demodata"
	"github.com/jackc/pgx/v5/pgxpool"
)

func SeedMainServiceData(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin demo data seed: %w", err)
	}
	defer tx.Rollback(ctx)

	for _, fixture := range demodata.Users() {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email) VALUES ($1, $2)
			ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email`, fixture.ID, fixture.Email); err != nil {
			return fmt.Errorf("seed main-service user %s: %w", fixture.Email, err)
		}
		for _, company := range fixture.Companies {
			if _, err := tx.Exec(ctx, `
				INSERT INTO companies (id, name) VALUES ($1, $2)
				ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`, company.ID, company.Name); err != nil {
				return fmt.Errorf("seed main-service company %s: %w", company.Name, err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO company_memberships (user_id, company_id) VALUES ($1, $2)
				ON CONFLICT DO NOTHING`, fixture.ID, company.ID); err != nil {
				return fmt.Errorf("grant %s access to %s: %w", fixture.Email, company.Name, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit demo data seed: %w", err)
	}
	return nil
}
