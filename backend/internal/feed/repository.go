package feed

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// Results are ordered by published_at DESC, then id DESC.
func (r *PostgresRepository) ListByCompany(ctx context.Context, companyID uuid.UUID, cursor *Cursor, limit int) ([]InsightCard, error) {
	query := `
		SELECT i.id, i.company_id, i.title, i.summary, i.published_at
		FROM insights i
		WHERE i.company_id = $1`
	args := []any{companyID}
	if cursor != nil {
		query += ` AND (i.published_at, i.id) < ($2, $3)`
		args = append(args, cursor.PublishedAt, cursor.ID)
	}
	query += fmt.Sprintf(` ORDER BY i.published_at DESC, i.id DESC LIMIT $%d`, len(args)+1)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]InsightCard, 0, limit)
	for rows.Next() {
		var item InsightCard
		if err := rows.Scan(&item.ID, &item.CompanyID, &item.Title, &item.Summary, &item.PublishedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) Get(ctx context.Context, insightID uuid.UUID) (Insight, error) {
	query := `
		SELECT i.id, i.company_id, i.title, i.summary, i.analysis, i.sources, i.published_at, i.created_at
		FROM insights i
		WHERE i.id = $1`
	args := []any{insightID}

	var insight Insight
	err := r.pool.QueryRow(ctx, query, args...).Scan(
		&insight.ID, &insight.CompanyID, &insight.Title, &insight.Summary,
		&insight.Analysis, &insight.Sources, &insight.PublishedAt, &insight.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Insight{}, ErrNotFound
	}
	return insight, err
}
