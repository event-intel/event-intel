package chat

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MessageCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type ThreadRecord struct {
	Thread
	CompanyID uuid.UUID
}

type Repository interface {
	GetOrCreateThread(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) (Thread, bool, error)
	GetThreadForUser(context.Context, uuid.UUID, uuid.UUID) (ThreadRecord, error)
	ListMessages(context.Context, uuid.UUID, *MessageCursor, int) ([]Message, error)
	ListAllMessages(context.Context, uuid.UUID) ([]Message, error)
	AddExchange(context.Context, Exchange) error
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

func (r *PostgresRepository) ListMessages(ctx context.Context, threadID uuid.UUID, cursor *MessageCursor, limit int) ([]Message, error) {
	query := `
		SELECT id, thread_id, role, content, created_at
		FROM chat_messages WHERE thread_id = $1`
	args := []any{threadID}
	if cursor != nil {
		query += ` AND (created_at, id) > ($2, $3)`
		args = append(args, cursor.CreatedAt, cursor.ID)
	}
	if cursor == nil {
		query += ` ORDER BY created_at, id LIMIT $2`
	} else {
		query += ` ORDER BY created_at, id LIMIT $4`
	}
	args = append(args, limit)
	return r.queryMessages(ctx, query, args...)
}

func (r *PostgresRepository) ListAllMessages(ctx context.Context, threadID uuid.UUID) ([]Message, error) {
	return r.queryMessages(ctx, `
		SELECT id, thread_id, role, content, created_at
		FROM chat_messages WHERE thread_id = $1
		ORDER BY created_at, id`, threadID)
}

func (r *PostgresRepository) queryMessages(ctx context.Context, query string, args ...any) ([]Message, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := make([]Message, 0)
	for rows.Next() {
		var message Message
		if err := rows.Scan(&message.ID, &message.ThreadID, &message.Role, &message.Content, &message.CreatedAt); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

func (r *PostgresRepository) AddExchange(ctx context.Context, exchange Exchange) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, message := range []Message{exchange.User, exchange.Assistant} {
		if _, err := tx.Exec(ctx, `
			INSERT INTO chat_messages (id, thread_id, role, content, created_at)
			VALUES ($1, $2, $3, $4, $5)`,
			message.ID, message.ThreadID, message.Role, message.Content, message.CreatedAt,
		); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
