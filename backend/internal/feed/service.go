package feed

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

var (
	ErrNotFound      = errors.New("not found")
	ErrInvalidInput  = errors.New("invalid input")
	ErrAlreadyHidden = errors.New("insight already hidden")
	ErrForbidden     = errors.New("forbidden")
)

// CompanyAccess проверяет, что userID имеет доступ к компании companyID.
// Реализация (PostgresAccessChecker в companies/repository.go) использует таблицу
// company_memberships. ВАЖНО: для ролей admin и service_lawyer проверка должна
// обходиться — см. сервисный слой ниже.
type CompanyAccess interface {
	HasAccess(ctx context.Context, userID, companyID uuid.UUID) (bool, error)
}

// Repository теперь знает про hidden_insights и фильтрует ленту по ним.
type Repository interface {
	ListByCompany(ctx context.Context, companyID uuid.UUID, cursor *Cursor, limit int, includeHidden bool) ([]InsightCard, error)
	Get(ctx context.Context, insightID uuid.UUID, includeHidden bool) (Insight, error)
	Hide(ctx context.Context, insightID, hiddenBy uuid.UUID, reason string) error
	Unhide(ctx context.Context, insightID uuid.UUID) error
	ListHidden(ctx context.Context, pageCursor *HiddenCursor, limit int) ([]HiddenInsight, error)
}

type Service struct {
	repo   Repository
	access CompanyAccess
}

func NewService(repo Repository, access CompanyAccess) *Service {
	return &Service{repo: repo, access: access}
}

// List выдаёт ленту инсайтов компании.
//
// Поведение:
//   - Если userID — admin или service_lawyer (модератор), includeHidden=true,
//     и лента содержит скрытые инсайты тоже.
//   - Иначе includeHidden=false, и скрытые исключаются.
//   - Для модераторов проверка company_memberships не делается (они видят все компании).
//   - Для обычных пользователей проверка company_memberships обязательна.
//
// Чтобы избежать циклической зависимости (feed импортирует auth, auth не зависит от feed),
// модераторские роли передаются строкой через параметр roles.
func (s *Service) List(ctx context.Context, userID, companyID uuid.UUID, roles []string, cursorText string, limit int) (Page, error) {
	if limit < 1 || limit > MaxLimit {
		return Page{}, ErrInvalidInput
	}
	cursor, err := decodeCursor(cursorText)
	if err != nil {
		return Page{}, ErrInvalidInput
	}

	isModerator := hasModeratorRole(roles)
	if !isModerator {
		allowed, err := s.access.HasAccess(ctx, userID, companyID)
		if err != nil {
			return Page{}, fmt.Errorf("check company access: %w", err)
		}
		if !allowed {
			return Page{}, ErrNotFound
		}
	}

	items, err := s.repo.ListByCompany(ctx, companyID, cursor, limit+1, isModerator)
	if err != nil {
		return Page{}, fmt.Errorf("list insights: %w", err)
	}
	page := Page{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		last := page.Items[len(page.Items)-1]
		page.NextCursor = encodeCursor(Cursor{PublishedAt: last.PublishedAt, ID: last.ID})
	}
	return page, nil
}

// Get возвращает полный инсайт для обычного пользователя.
func (s *Service) Get(ctx context.Context, userID, insightID uuid.UUID) (Insight, error) {
	return s.GetForRoles(ctx, userID, insightID, nil)
}

// GetForRoles возвращает полный инсайт по ID с учетом ролей пользователя.
//
// Видимость:
//   - Для модераторов скрытый инсайт всё равно возвращается.
//   - Для обычных пользователей скрытый инсайт возвращает ErrNotFound (404).
//   - Для обычных пользователей проверяется company_memberships.
func (s *Service) GetForRoles(ctx context.Context, userID, insightID uuid.UUID, roles []string) (Insight, error) {
	isModerator := hasModeratorRole(roles)
	insight, err := s.repo.Get(ctx, insightID, isModerator)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Insight{}, ErrNotFound
		}
		return Insight{}, fmt.Errorf("get insight: %w", err)
	}
	if !isModerator {
		allowed, err := s.access.HasAccess(ctx, userID, insight.CompanyID)
		if err != nil {
			return Insight{}, fmt.Errorf("check company access: %w", err)
		}
		if !allowed {
			return Insight{}, ErrNotFound
		}
	}
	return insight, nil
}

// Hide скрывает инсайт из публичной ленты.
// Доступ: только admin и service_lawyer (мiddleware RequireRole).
// Причина обязательна — попадает в hidden_insights.reason.
func (s *Service) Hide(ctx context.Context, insightID, hiddenBy uuid.UUID, reason string) error {
	reason = normalizeReason(reason)
	if reason == "" {
		return ErrInvalidInput
	}
	if err := s.repo.Hide(ctx, insightID, hiddenBy, reason); err != nil {
		if errors.Is(err, ErrAlreadyHidden) {
			return ErrAlreadyHidden
		}
		return fmt.Errorf("hide insight: %w", err)
	}
	return nil
}

// Unhide снимает скрытие с инсайта.
// Доступ: только admin и service_lawyer.
func (s *Service) Unhide(ctx context.Context, insightID uuid.UUID) error {
	if err := s.repo.Unhide(ctx, insightID); err != nil {
		return fmt.Errorf("unhide insight: %w", err)
	}
	return nil
}

// ListHidden — для модераторского UI: список всех скрытых инсайтов
// (с компанией, причиной, кто скрыл).
func (s *Service) ListHidden(ctx context.Context, cursorText string, limit int) (HiddenPage, error) {
	if limit < 1 || limit > MaxLimit {
		return HiddenPage{}, ErrInvalidInput
	}
	cursor, err := decodeHiddenCursor(cursorText)
	if err != nil {
		return HiddenPage{}, ErrInvalidInput
	}
	items, err := s.repo.ListHidden(ctx, cursor, limit+1)
	if err != nil {
		return HiddenPage{}, fmt.Errorf("list hidden: %w", err)
	}
	page := HiddenPage{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		last := page.Items[len(page.Items)-1]
		page.NextCursor = encodeHiddenCursor(HiddenCursor{HiddenAt: last.HiddenAt, InsightID: last.InsightID})
	}
	return page, nil
}

func hasModeratorRole(roles []string) bool {
	for _, r := range roles {
		if r == "admin" || r == "service_lawyer" {
			return true
		}
	}
	return false
}

func normalizeReason(s string) string {
	s = trimSpace(s)
	if s == "" {
		return ""
	}
	return s
}

// trimSpace оставлен отдельной функцией, чтобы не тащить strings в этот файл
// (он используется только в одном месте).
func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

// ─────────────────────────────────────────────────────────────────────────────
// Cursor для ленты (published_at DESC, id DESC).
// ─────────────────────────────────────────────────────────────────────────────
type Cursor struct {
	PublishedAt time.Time
	ID          uuid.UUID
}

type cursorPayload struct {
	PublishedAt time.Time `json:"published_at"`
	ID          uuid.UUID `json:"id"`
}

func encodeCursor(c Cursor) string {
	data, _ := json.Marshal(cursorPayload{PublishedAt: c.PublishedAt, ID: c.ID})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeCursor(value string) (*Cursor, error) {
	if value == "" {
		return nil, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	var p cursorPayload
	if err := json.Unmarshal(data, &p); err != nil || p.PublishedAt.IsZero() || p.ID == uuid.Nil {
		return nil, errors.New("invalid cursor")
	}
	return &Cursor{PublishedAt: p.PublishedAt, ID: p.ID}, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Cursor для ListHidden (hidden_at DESC, insight_id DESC).
// ─────────────────────────────────────────────────────────────────────────────
type HiddenCursor struct {
	HiddenAt  time.Time
	InsightID uuid.UUID
}

type hiddenCursorPayload struct {
	HiddenAt  time.Time `json:"hidden_at"`
	InsightID uuid.UUID `json:"insight_id"`
}

func encodeHiddenCursor(c HiddenCursor) string {
	data, _ := json.Marshal(hiddenCursorPayload{HiddenAt: c.HiddenAt, InsightID: c.InsightID})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeHiddenCursor(value string) (*HiddenCursor, error) {
	if value == "" {
		return nil, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	var p hiddenCursorPayload
	if err := json.Unmarshal(data, &p); err != nil || p.HiddenAt.IsZero() || p.InsightID == uuid.Nil {
		return nil, errors.New("invalid cursor")
	}
	return &HiddenCursor{HiddenAt: p.HiddenAt, InsightID: p.InsightID}, nil
}
