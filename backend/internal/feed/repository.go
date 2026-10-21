package feed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Cursor struct {
	PublishedAt time.Time
	ID          uuid.UUID
}

type Repository interface {
	ListByCompany(context.Context, uuid.UUID, *Cursor, int) ([]InsightCard, error)
	Get(context.Context, uuid.UUID) (Insight, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) ListByCompany(ctx context.Context, companyID uuid.UUID, cursor *Cursor, limit int) ([]InsightCard, error) {
	query := `
		SELECT id, company_id, title, summary, published_at
		FROM insights
		WHERE company_id = $1`
	args := []any{companyID}
	if cursor != nil {
		query += ` AND (published_at, id) < ($2, $3)`
		args = append(args, cursor.PublishedAt, cursor.ID)
	}
	query += fmt.Sprintf(` ORDER BY published_at DESC, id DESC LIMIT $%d`, len(args)+1)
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
	var insight Insight
	err := r.pool.QueryRow(ctx, `
		SELECT id, company_id, title, summary, analysis, sources, published_at, created_at
		FROM insights WHERE id = $1`, insightID).Scan(
		&insight.ID, &insight.CompanyID, &insight.Title, &insight.Summary,
		&insight.Analysis, &insight.Sources, &insight.PublishedAt, &insight.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Insight{}, ErrNotFound
	}
	return insight, err
}
