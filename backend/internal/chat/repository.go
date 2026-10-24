package chat

import (
	"context"
	"errors"
	"log/slog"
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
	ListMessages(ctx context.Context, threadID uuid.UUID, offset, limit int) ([]Message, bool, error)
	LockThread(ctx context.Context, threadID uuid.UUID) (ThreadMessageLease, bool, error)
}

type ThreadMessageLease interface {
	CountMessages(context.Context) (int, error)
	ListMessages(context.Context, int, int) ([]Message, bool, error)
	SaveExchange(context.Context, Message, Message) error
	Release()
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

func (r *PostgresRepository) ListMessages(ctx context.Context, threadID uuid.UUID, offset, limit int) ([]Message, bool, error) {
	if limit <= 0 {
		limit = DefaultLimit
	}
	query := `
		SELECT id, thread_id, role, content, created_at
		FROM chat_messages
		WHERE thread_id = $1
		ORDER BY created_at ASC, id ASC
		LIMIT $2 OFFSET $3`

	rows, err := r.pool.Query(ctx, query, threadID, limit+1, offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.ThreadID, &m.Role, &m.Content, &m.CreatedAt); err != nil {
			return nil, false, err
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}
	return messages, hasMore, nil
}

func (r *PostgresRepository) LockThread(ctx context.Context, threadID uuid.UUID) (ThreadMessageLease, bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}

	var acquired bool
	err = conn.QueryRow(ctx, `
		SELECT pg_try_advisory_lock(hashtextextended($1::text, 0))`,
		threadID.String(),
	).Scan(&acquired)
	if err != nil {
		discardThreadLockConnection(conn, threadID, err)
		return nil, false, err
	}
	if !acquired {
		conn.Release()
		return nil, false, nil
	}

	return &postgresThreadMessageLease{conn: conn, threadID: threadID}, true, nil
}

type postgresThreadMessageLease struct {
	conn     *pgxpool.Conn
	threadID uuid.UUID
}

func (l *postgresThreadMessageLease) CountMessages(ctx context.Context) (int, error) {
	var count int
	err := l.conn.QueryRow(ctx, `SELECT COUNT(*) FROM chat_messages WHERE thread_id = $1`, l.threadID).Scan(&count)
	return count, err
}

func (l *postgresThreadMessageLease) ListMessages(ctx context.Context, offset, limit int) ([]Message, bool, error) {
	if limit <= 0 {
		limit = DefaultLimit
	}
	rows, err := l.conn.Query(ctx, `
		SELECT id, thread_id, role, content, created_at
		FROM chat_messages
		WHERE thread_id = $1
		ORDER BY created_at ASC, id ASC
		LIMIT $2 OFFSET $3`, l.threadID, limit+1, offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	messages := make([]Message, 0, limit+1)
	for rows.Next() {
		var message Message
		if err := rows.Scan(&message.ID, &message.ThreadID, &message.Role, &message.Content, &message.CreatedAt); err != nil {
			return nil, false, err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}
	return messages, hasMore, nil
}

func (l *postgresThreadMessageLease) SaveExchange(ctx context.Context, userMsg, assistantMsg Message) error {
	tx, err := l.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	const insertQuery = `
		INSERT INTO chat_messages (id, thread_id, role, content, created_at)
		VALUES ($1, $2, $3, $4, $5)`
	if _, err := tx.Exec(ctx, insertQuery, userMsg.ID, userMsg.ThreadID, userMsg.Role, userMsg.Content, userMsg.CreatedAt); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, insertQuery, assistantMsg.ID, assistantMsg.ThreadID, assistantMsg.Role, assistantMsg.Content, assistantMsg.CreatedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (l *postgresThreadMessageLease) Release() {
	unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var unlocked bool
	err := l.conn.QueryRow(unlockCtx, `
		SELECT pg_advisory_unlock(hashtextextended($1::text, 0))`,
		l.threadID.String(),
	).Scan(&unlocked)
	if err == nil && unlocked {
		l.conn.Release()
		return
	}

	if err != nil {
		slog.Error("could not release chat thread advisory lock; closing its connection",
			"thread_id", l.threadID, "error", err)
	} else {
		slog.Error("chat thread advisory lock was not held during release",
			"thread_id", l.threadID)
	}
	discardThreadLockConnection(l.conn, l.threadID, err)
}

func discardThreadLockConnection(conn *pgxpool.Conn, threadID uuid.UUID, cause error) {
	closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer closeCancel()
	rawConn := conn.Hijack()
	if closeErr := rawConn.Close(closeCtx); closeErr != nil {
		slog.Error("could not close connection holding chat thread advisory lock",
			"thread_id", threadID, "cause", cause, "error", closeErr)
	}
}
