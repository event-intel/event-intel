package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Errors, возвращаемые сервисом.
var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidInput = errors.New("invalid input")
)

// User — профиль, известный бэку. ID — это Keycloak sub (UUID).
// Roles — срез ролей из JWT, синхронизированный в user_roles.
type User struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Roles     []string  `json:"roles"`
	CreatedAt time.Time `json:"created_at"`
}

// HasRole и IsAdminOrLawyer живут в roles.go.

// Repository — зависимость сервиса от БД.
//
// UpsertUserFromKeycloak создаёт/обновляет профиль пользователя по sub
// и синхронизирует роли: неизвестные локальные роли удаляются, новые добавляются.
// Это делает middleware Authenticate идемпотентным при последовательных запросах
// с разными ролями (например, после отзыва роли админом в Keycloak).
type Repository interface {
	UpsertUserFromKeycloak(ctx context.Context, id uuid.UUID, email string, roles []string) (User, error)
	ListUserRoles(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// Service — тонкий слой над репозиторием.
//
// В отличие от предыдущей самописной реализации, в нем нет логики пароля и
// сессий — всё это делает Keycloak. Сервис нужен только для синхронизации
// профиля и ролей в локальную БД при запросе через middleware.
type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// SyncUserFromClaims создаёт/обновляет профиль пользователя по claims из JWT
// и возвращает текущее состояние (с ролями из БД, чтобы быть на стороне БД
// при проверках на уровне SQL).
func (s *Service) SyncUserFromClaims(ctx context.Context, claims Claims) (User, error) {
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return User{}, fmt.Errorf("%w: sub is not a UUID: %v", ErrUnauthorized, err)
	}
	roles := filterKnownRoles(claims.RealmAccess.Roles)
	if len(roles) == 0 {
		// Если из Keycloak пришёл пользователь без известных ролей, считаем его
		// обычным пользователем — роль `user` выдаётся в realm как default.
		roles = []string{RoleUser}
	}
	user, err := s.repo.UpsertUserFromKeycloak(ctx, id, claims.Email, roles)
	if err != nil {
		return User{}, fmt.Errorf("upsert user: %w", err)
	}
	return user, nil
}

// filterKnownRoles оставляет только роли, известные бэку.
// Keycloak добавляет технические роли (default-roles-event-intel, offline_access, ...)
// в realm_access.roles — мы их игнорируем.
func filterKnownRoles(roles []string) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		if IsValidRole(r) {
			out = append(out, r)
		}
	}
	return out
}
