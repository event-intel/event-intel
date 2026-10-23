package feed

import (
	"context"
	"errors"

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
func (r *PostgresRepository) Get(ctx context.Context, insightID uuid.UUID) (Insight, error) {
	query := `
		SELECT i.id, i.company_id, i.ml_insight_id, i.document_id, i.title, i.summary, i.analysis, i.sources, i.created_at
		FROM insights i
		WHERE i.id = $1`

	var insight Insight
	err := r.pool.QueryRow(ctx, query, insightID).Scan(
		&insight.ID, &insight.CompanyID, &insight.MLInsightID, &insight.DocumentID, &insight.Title, &insight.Summary,
		&insight.Analysis, &insight.Sources, &insight.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Insight{}, ErrNotFound
	}
	return insight, err
}

func (r *PostgresRepository) Upsert(ctx context.Context, insight Insight) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO insights (id, company_id, ml_insight_id, document_id, title, summary, analysis, sources)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb)
		ON CONFLICT (id) DO UPDATE SET
			company_id = EXCLUDED.company_id,
			ml_insight_id = EXCLUDED.ml_insight_id,
			document_id = EXCLUDED.document_id,
			title = EXCLUDED.title,
			summary = EXCLUDED.summary,
			analysis = EXCLUDED.analysis,
			sources = EXCLUDED.sources`,
		insight.ID, insight.CompanyID, insight.MLInsightID, insight.DocumentID, insight.Title, insight.Summary, insight.Analysis, insight.Sources,
	)
	return err
}
