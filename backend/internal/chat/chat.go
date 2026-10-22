package chat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/event-intel/event-intel/backend/internal/feed"
	"github.com/google/uuid"
)

const (
	DefaultLimit    = 50
	MaxLimit        = 100
	MaxMessageRunes = 4000
	StubAnswer      = "Демонстрационный ответ: интеграция с ML пока не подключена"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
)

type Thread struct {
	ID        uuid.UUID `json:"id"`
	InsightID uuid.UUID `json:"insight_id"`
	CreatedAt time.Time `json:"created_at"`
}

type Message struct {
	ID        uuid.UUID `json:"id"`
	ThreadID  uuid.UUID `json:"thread_id"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

type MessagePage struct {
	Items      []Message `json:"items"`
	NextCursor string    `json:"next_cursor,omitempty"`
}

type Exchange struct {
	User      Message `json:"user"`
	Assistant Message `json:"assistant"`
}

type AnswerGenerator interface {
	Generate(context.Context, feed.Insight, []Message, string) (string, error)
}

type StubAnswerGenerator struct{}

func (StubAnswerGenerator) Generate(context.Context, feed.Insight, []Message, string) (string, error) {
	return StubAnswer, nil
}

type InsightProvider interface {
	GetForRoles(context.Context, uuid.UUID, uuid.UUID, []string) (feed.Insight, error)
}

type CompanyAccess interface {
	HasAccess(context.Context, uuid.UUID, uuid.UUID) (bool, error)
}

type Service struct {
	repo      Repository
	insights  InsightProvider
	access    CompanyAccess
	generator AnswerGenerator
	now       func() time.Time
}

func NewService(repo Repository, insights InsightProvider, access CompanyAccess, generator AnswerGenerator) *Service {
	return &Service{repo: repo, insights: insights, access: access, generator: generator, now: time.Now}
}

func (s *Service) GetOrCreate(ctx context.Context, userID, insightID uuid.UUID, roles []string) (Thread, bool, error) {
	if _, err := s.insights.GetForRoles(ctx, userID, insightID, roles); err != nil {
		if errors.Is(err, feed.ErrNotFound) {
			return Thread{}, false, ErrNotFound
		}
		return Thread{}, false, fmt.Errorf("authorize insight: %w", err)
	}
	thread, created, err := s.repo.GetOrCreateThread(ctx, uuid.New(), userID, insightID, s.now())
	if err != nil {
		return Thread{}, false, fmt.Errorf("get or create thread: %w", err)
	}
	return thread, created, nil
}

func (s *Service) ListMessages(ctx context.Context, userID, threadID uuid.UUID, cursorText string, limit int, roles []string) (MessagePage, error) {
	if limit < 1 || limit > MaxLimit {
		return MessagePage{}, ErrInvalidInput
	}
	cursor, err := decodeMessageCursor(cursorText)
	if err != nil {
		return MessagePage{}, ErrInvalidInput
	}
	if _, err := s.authorizeThread(ctx, userID, threadID, roles); err != nil {
		return MessagePage{}, err
	}
	messages, err := s.repo.ListMessages(ctx, threadID, cursor, limit+1)
	if err != nil {
		return MessagePage{}, fmt.Errorf("list messages: %w", err)
	}
	page := MessagePage{Items: messages}
	if len(messages) > limit {
		page.Items = messages[:limit]
		last := page.Items[len(page.Items)-1]
		page.NextCursor = encodeMessageCursor(MessageCursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return page, nil
}

func (s *Service) AddMessage(ctx context.Context, userID, threadID uuid.UUID, content string, roles []string) (Exchange, error) {
	content = strings.TrimSpace(content)
	if content == "" || !utf8.ValidString(content) || utf8.RuneCountInString(content) > MaxMessageRunes {
		return Exchange{}, ErrInvalidInput
	}
	thread, err := s.authorizeThread(ctx, userID, threadID, roles)
	if err != nil {
		return Exchange{}, err
	}
	insight, err := s.insights.GetForRoles(ctx, userID, thread.InsightID, roles)
	if err != nil {
		if errors.Is(err, feed.ErrNotFound) {
			return Exchange{}, ErrNotFound
		}
		return Exchange{}, fmt.Errorf("load insight: %w", err)
	}
	history, err := s.repo.ListAllMessages(ctx, threadID)
	if err != nil {
		return Exchange{}, fmt.Errorf("load chat history: %w", err)
	}
	answer, err := s.generator.Generate(ctx, insight, history, content)
	if err != nil {
		return Exchange{}, fmt.Errorf("generate answer: %w", err)
	}
	answer = strings.TrimSpace(answer)
	if answer == "" || !utf8.ValidString(answer) || utf8.RuneCountInString(answer) > MaxMessageRunes {
		return Exchange{}, fmt.Errorf("generate answer: invalid generator output")
	}
	now := s.now().UTC()
	exchange := Exchange{
		User:      Message{ID: uuid.New(), ThreadID: threadID, Role: "user", Content: content, CreatedAt: now},
		Assistant: Message{ID: uuid.New(), ThreadID: threadID, Role: "assistant", Content: answer, CreatedAt: now.Add(time.Microsecond)},
	}
	// Generation happens before this atomic write; a future network generator must remain outside the DB transaction.
	if err := s.repo.AddExchange(ctx, exchange); err != nil {
		return Exchange{}, fmt.Errorf("save chat exchange: %w", err)
	}
	return exchange, nil
}

func (s *Service) authorizeThread(ctx context.Context, userID, threadID uuid.UUID, roles []string) (ThreadRecord, error) {
	thread, err := s.repo.GetThreadForUser(ctx, threadID, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ThreadRecord{}, ErrNotFound
		}
		return ThreadRecord{}, fmt.Errorf("get thread: %w", err)
	}
	if !hasModeratorRole(roles) {
		allowed, err := s.access.HasAccess(ctx, userID, thread.CompanyID)
		if err != nil {
			return ThreadRecord{}, fmt.Errorf("check company access: %w", err)
		}
		if !allowed {
			return ThreadRecord{}, ErrNotFound
		}
	}
	return thread, nil
}

func hasModeratorRole(roles []string) bool {
	for _, role := range roles {
		if role == "admin" || role == "service_lawyer" {
			return true
		}
	}
	return false
}

type messageCursorPayload struct {
	CreatedAt time.Time `json:"created_at"`
	ID        uuid.UUID `json:"id"`
}

func encodeMessageCursor(cursor MessageCursor) string {
	data, _ := json.Marshal(messageCursorPayload{CreatedAt: cursor.CreatedAt, ID: cursor.ID})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeMessageCursor(value string) (*MessageCursor, error) {
	if value == "" {
		return nil, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	var payload messageCursorPayload
	if err := json.Unmarshal(data, &payload); err != nil || payload.CreatedAt.IsZero() || payload.ID == uuid.Nil {
		return nil, errors.New("invalid cursor")
	}
	return &MessageCursor{CreatedAt: payload.CreatedAt, ID: payload.ID}, nil
}
