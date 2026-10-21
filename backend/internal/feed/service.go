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
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
)

type CompanyAccess interface {
	HasAccess(context.Context, uuid.UUID, uuid.UUID) (bool, error)
}

type Service struct {
	repo   Repository
	access CompanyAccess
}

func NewService(repo Repository, access CompanyAccess) *Service {
	return &Service{repo: repo, access: access}
}

func (s *Service) List(ctx context.Context, userID, companyID uuid.UUID, cursorText string, limit int) (Page, error) {
	if limit < 1 || limit > MaxLimit {
		return Page{}, ErrInvalidInput
	}
	cursor, err := decodeCursor(cursorText)
	if err != nil {
		return Page{}, ErrInvalidInput
	}
	allowed, err := s.access.HasAccess(ctx, userID, companyID)
	if err != nil {
		return Page{}, fmt.Errorf("check company access: %w", err)
	}
	if !allowed {
		return Page{}, ErrNotFound
	}

	items, err := s.repo.ListByCompany(ctx, companyID, cursor, limit+1)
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

func (s *Service) Get(ctx context.Context, userID, insightID uuid.UUID) (Insight, error) {
	insight, err := s.repo.Get(ctx, insightID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Insight{}, ErrNotFound
		}
		return Insight{}, fmt.Errorf("get insight: %w", err)
	}
	allowed, err := s.access.HasAccess(ctx, userID, insight.CompanyID)
	if err != nil {
		return Insight{}, fmt.Errorf("check company access: %w", err)
	}
	if !allowed {
		return Insight{}, ErrNotFound
	}
	return insight, nil
}

type cursorPayload struct {
	PublishedAt time.Time `json:"published_at"`
	ID          uuid.UUID `json:"id"`
}

func encodeCursor(cursor Cursor) string {
	data, _ := json.Marshal(cursorPayload{PublishedAt: cursor.PublishedAt, ID: cursor.ID})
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
	var payload cursorPayload
	if err := json.Unmarshal(data, &payload); err != nil || payload.PublishedAt.IsZero() || payload.ID == uuid.Nil {
		return nil, errors.New("invalid cursor")
	}
	return &Cursor{PublishedAt: payload.PublishedAt, ID: payload.ID}, nil
}
