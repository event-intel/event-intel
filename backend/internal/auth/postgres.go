package auth

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository реализует Repository через pgx.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// UpsertUserFromKeycloak в одной транзакции:
//  1. INSERT ... ON CONFLICT (id) DO UPDATE для users — создаёт профиль или
//     обновляет email (email в Keycloak может измениться администратором).
//  2. Полная пересборка ролей в user_roles — старые удаляются, новые вставляются.
//
// Полная пересборка проще, чем diff, и атомарно закрывает гонку между двумя
// параллельными запросами: последний выигрывает, в итоге состояние ролей
// соответствует одному из валидных токенов, а не смеси.
func (r *PostgresRepository) UpsertUserFromKeycloak(ctx context.Context, id uuid.UUID, email string, roles []string) (User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)

	var user User
	err = tx.QueryRow(ctx, `
                INSERT INTO users (id, email, keycloak_sub)
                VALUES ($1, $2, $1::text)
                ON CONFLICT (id) DO UPDATE SET
                        email = EXCLUDED.email,
                        keycloak_sub = EXCLUDED.keycloak_sub
                RETURNING id, email, created_at`,
		id, email,
	).Scan(&user.ID, &user.Email, &user.CreatedAt)
	if err != nil {
		return User{}, err
	}

	// Полная пересборка ролей.
	if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, id); err != nil {
		return User{}, err
	}
	for _, role := range roles {
		if !IsValidRole(role) {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO user_roles (user_id, role) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			id, role,
		); err != nil {
			return User{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, err
	}

	user.Roles = roles
	return user, nil
}

// ListUserRoles возвращает роли пользователя из user_roles.
// Используется в handler-е /me, чтобы не тащить роли из токена (БД — источник правды).
func (r *PostgresRepository) ListUserRoles(ctx context.Context, userID uuid.UUID) ([]string, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT role FROM user_roles WHERE user_id = $1 ORDER BY role`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	roles := make([]string, 0)
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

// FindUserByID загружает профиль пользователя из БД.
// Используется в чатах/ленте для получения user_id авторизованного пользователя
// по его sub из контекста.
//
// Замечание: на нормальном пути мы берём user_id из контекста, и этот метод
// не нужен. Он оставлен для служебных use-case-ов (например, кто создал запись
// hidden_insights — надо показать email).
func (r *PostgresRepository) FindUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	var user User
	err := r.pool.QueryRow(ctx,
		`SELECT id, email, created_at FROM users WHERE id = $1`, id,
	).Scan(&user.ID, &user.Email, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUnauthorized
	}
	if err != nil {
		return User{}, err
	}
	roles, err := r.ListUserRoles(ctx, id)
	if err != nil {
		return User{}, err
	}
	user.Roles = roles
	return user, nil
}
