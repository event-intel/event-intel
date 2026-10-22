package feed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/event-intel/event-intel/backend/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// ListByCompany возвращает карточки инсайтов компании.
//
// includeHidden=false — исключает инсайты, скрытые модератором.
// includeHidden=true  — возвращает все, включая скрытые (для модераторского UI).
//
// Сортировка: published_at DESC, id DESC — как и в исходной реализации.
func (r *PostgresRepository) ListByCompany(ctx context.Context, companyID uuid.UUID, cursor *auth.Cursor, limit int, includeHidden bool) ([]auth.InsightCard, error) {
	query := `
		SELECT i.id, i.company_id, i.title, i.summary, i.published_at
		FROM insights i`
	args := []any{companyID}
	if !includeHidden {
		query += ` LEFT JOIN hidden_insights h ON h.insight_id = i.id`
	}
	query += ` WHERE i.company_id = $1`
	if !includeHidden {
		query += ` AND h.insight_id IS NULL`
	}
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

	items := make([]auth.InsightCard, 0, limit)
	for rows.Next() {
		var item auth.InsightCard
		if err := rows.Scan(&item.ID, &item.CompanyID, &item.Title, &item.Summary, &item.PublishedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Get возвращает полный инсайт по ID.
//
// includeHidden=false — для скрытого инсайта возвращает ErrNotFound (404).
// includeHidden=true  — возвращает даже если скрыт.
func (r *PostgresRepository) Get(ctx context.Context, insightID uuid.UUID, includeHidden bool) (auth.Insight, error) {
	query := `
		SELECT i.id, i.company_id, i.title, i.summary, i.analysis, i.sources, i.published_at, i.created_at
		FROM insights i`
	args := []any{insightID}
	if !includeHidden {
		query += ` LEFT JOIN hidden_insights h ON h.insight_id = i.id`
	}
	query += ` WHERE i.id = $1`
	if !includeHidden {
		query += ` AND h.insight_id IS NULL`
	}

	var insight auth.Insight
	err := r.pool.QueryRow(ctx, query, args...).Scan(
		&insight.ID, &insight.CompanyID, &insight.Title, &insight.Summary,
		&insight.Analysis, &insight.Sources, &insight.PublishedAt, &insight.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Insight{}, auth.ErrNotFound
	}
	return insight, err
}

// Hide помечает инсайт как скрытый модератором.
// Если уже скрыт — возвращает ErrAlreadyHidden (409).
// reason сохраняется в hidden_insights.reason для аудита.
func (r *PostgresRepository) Hide(ctx context.Context, insightID, hiddenBy uuid.UUID, reason string) error {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO hidden_insights (insight_id, hidden_by, reason)
		VALUES ($1, $2, $3)
		ON CONFLICT (insight_id) DO NOTHING`,
		insightID, hiddenBy, reason,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			// FK violation: insight не существует.
			return auth.ErrNotFound
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return auth.ErrAlreadyHidden
	}
	return nil
}

// Unhide удаляет запись из hidden_insights.
// Если не было скрытия — тихо noop (идемпотент).
func (r *PostgresRepository) Unhide(ctx context.Context, insightID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM hidden_insights WHERE insight_id = $1`, insightID)
	return err
}

// HiddenInsight — DTO для ListHidden.
type HiddenInsight struct {
	InsightID     uuid.UUID `json:"insight_id"`
	CompanyID     uuid.UUID `json:"company_id"`
	Title         string    `json:"title"`
	Summary       string    `json:"summary"`
	PublishedAt   time.Time `json:"published_at"`
	HiddenBy      uuid.UUID `json:"hidden_by"`
	HiddenByEmail string    `json:"hidden_by_email"`
	Reason        string    `json:"reason"`
	HiddenAt      time.Time `json:"hidden_at"`
}

// ListHidden возвращает все скрытые инсайты (с компанией, причиной, модератором).
//
// Сортировка: hidden_at DESC, insight_id DESC (сначала недавно скрытые).
// Используется только модераторами (admin, service_lawyer).
func (r *PostgresRepository) ListHidden(ctx context.Context, cursor *auth.HiddenCursor, limit int) ([]HiddenInsight, error) {
	query := `
		SELECT h.insight_id, i.company_id, i.title, i.summary, i.published_at,
		       h.hidden_by, u.email, h.reason, h.hidden_at
		FROM hidden_insights h
		JOIN insights i ON i.id = h.insight_id
		JOIN users u ON u.id = h.hidden_by`
	args := []any{}
	if cursor != nil {
		query += ` WHERE (h.hidden_at, h.insight_id) < ($1, $2)`
		args = append(args, cursor.HiddenAt, cursor.InsightID)
	}
	query += fmt.Sprintf(` ORDER BY h.hidden_at DESC, h.insight_id DESC LIMIT $%d`, len(args)+1)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]HiddenInsight, 0, limit)
	for rows.Next() {
		var item HiddenInsight
		if err := rows.Scan(
			&item.InsightID, &item.CompanyID, &item.Title, &item.Summary, &item.PublishedAt,
			&item.HiddenBy, &item.HiddenByEmail, &item.Reason, &item.HiddenAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
