package chat

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ThreadRecord struct {
	Thread
	CompanyID string
}

type Repository interface {
	GetOrCreateThread(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) (Thread, bool, error)
	GetThreadForUser(context.Context, uuid.UUID, uuid.UUID) (ThreadRecord, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) GetOrCreateThread(ctx context.Context, id, userID, insightID uuid.UUID, createdAt time.Time) (Thread, bool, error) {
	var thread Thread
	var created bool
	err := r.pool.QueryRow(ctx, `
		INSERT INTO chat_threads (id, user_id, insight_id, created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, insight_id) DO UPDATE SET insight_id = EXCLUDED.insight_id
		RETURNING id, insight_id, created_at, (xmax = 0)`, id, userID, insightID, createdAt,
	).Scan(&thread.ID, &thread.InsightID, &thread.CreatedAt, &created)
	return thread, created, err
}

func (r *PostgresRepository) GetThreadForUser(ctx context.Context, threadID, userID uuid.UUID) (ThreadRecord, error) {
	var thread ThreadRecord
	err := r.pool.QueryRow(ctx, `
		SELECT t.id, t.insight_id, t.created_at, i.company_id
		FROM chat_threads t
		JOIN insights i ON i.id = t.insight_id
		WHERE t.id = $1 AND t.user_id = $2`, threadID, userID,
	).Scan(&thread.ID, &thread.InsightID, &thread.CreatedAt, &thread.CompanyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ThreadRecord{}, ErrNotFound
	}
	return thread, err
}
