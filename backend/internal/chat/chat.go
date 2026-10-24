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
	DefaultLimit         = 50
	MaxLimit             = 100
	MaxMessageRunes      = 4000
	MaxMessagesPerThread = 20
)

var (
	ErrNotFound            = errors.New("not found")
	ErrInvalidInput        = errors.New("invalid input")
	ErrMessageLimitReached = errors.New("message limit reached: max 20 messages per chat thread")
	ErrThreadBusy          = errors.New("chat thread is processing another message")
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

type Conversation interface {
	Generate(ctx context.Context, insight feed.Insight, message string, history []Message) (string, error)
}

type InsightProvider interface {
	Get(context.Context, uuid.UUID, uuid.UUID) (feed.Insight, error)
}

type CompanyAccess interface {
	HasAccess(context.Context, uuid.UUID, string) (bool, error)
}

type Service struct {
	repo         Repository
	insights     InsightProvider
	access       CompanyAccess
	conversation Conversation
	now          func() time.Time
}

func NewService(repo Repository, insights InsightProvider, access CompanyAccess, conversation Conversation) *Service {
	return &Service{repo: repo, insights: insights, access: access, conversation: conversation, now: time.Now}
}

func (s *Service) GetOrCreate(ctx context.Context, userID, insightID uuid.UUID) (Thread, bool, error) {
	if _, err := s.insights.Get(ctx, userID, insightID); err != nil {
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

func (s *Service) ListMessages(ctx context.Context, userID, threadID uuid.UUID, cursorText string, limit int) (MessagePage, error) {
	if limit < 1 || limit > MaxLimit {
		return MessagePage{}, ErrInvalidInput
	}
	cursor, err := decodeMessageCursor(cursorText)
	if err != nil {
		return MessagePage{}, ErrInvalidInput
	}
	_, err = s.authorizeThread(ctx, userID, threadID)
	if err != nil {
		return MessagePage{}, err
	}
	items, hasMore, err := s.repo.ListMessages(ctx, threadID, cursor.Offset, limit)
	if err != nil {
		return MessagePage{}, fmt.Errorf("list chat messages from db: %w", err)
	}
	if items == nil {
		items = []Message{}
	}
	page := MessagePage{Items: items}
	if hasMore {
		page.NextCursor = encodeMessageCursor(cursor.Offset + len(items))
	}
	return page, nil
}

func (s *Service) AddMessage(ctx context.Context, userID, threadID uuid.UUID, content string) (Exchange, error) {
	content = strings.TrimSpace(content)
	if content == "" || !utf8.ValidString(content) || utf8.RuneCountInString(content) > MaxMessageRunes {
		return Exchange{}, ErrInvalidInput
	}
	thread, err := s.authorizeThread(ctx, userID, threadID)
	if err != nil {
		return Exchange{}, err
	}

	insight, err := s.insights.Get(ctx, userID, thread.InsightID)
	if err != nil {
		if errors.Is(err, feed.ErrNotFound) {
			return Exchange{}, ErrNotFound
		}
		return Exchange{}, fmt.Errorf("load insight: %w", err)
	}

	messageLease, acquired, err := s.repo.LockThread(ctx, threadID)
	if err != nil {
		return Exchange{}, fmt.Errorf("lock chat thread: %w", err)
	}
	if !acquired {
		return Exchange{}, ErrThreadBusy
	}
	defer messageLease.Release()

	count, err := messageLease.CountMessages(ctx)
	if err != nil {
		return Exchange{}, fmt.Errorf("count messages: %w", err)
	}
	if count+2 > MaxMessagesPerThread {
		return Exchange{}, ErrMessageLimitReached
	}

	history, _, err := messageLease.ListMessages(ctx, 0, MaxMessagesPerThread)
	if err != nil {
		return Exchange{}, fmt.Errorf("load chat history: %w", err)
	}
	answer, err := s.conversation.Generate(ctx, insight, content, history)
	if err != nil {
		return Exchange{}, fmt.Errorf("generate answer: %w", err)
	}
	answer = strings.TrimSpace(answer)
	if answer == "" || !utf8.ValidString(answer) || utf8.RuneCountInString(answer) > MaxMessageRunes {
		return Exchange{}, fmt.Errorf("generate answer: invalid generator output")
	}
	now := s.now().UTC()
	userMsg := Message{ID: uuid.New(), ThreadID: threadID, Role: "user", Content: content, CreatedAt: now}
	assistantMsg := Message{ID: uuid.New(), ThreadID: threadID, Role: "assistant", Content: answer, CreatedAt: now.Add(time.Microsecond)}

	if err := messageLease.SaveExchange(ctx, userMsg, assistantMsg); err != nil {
		return Exchange{}, fmt.Errorf("save chat exchange to db: %w", err)
	}

	return Exchange{
		User:      userMsg,
		Assistant: assistantMsg,
	}, nil
}

func (s *Service) authorizeThread(ctx context.Context, userID, threadID uuid.UUID) (ThreadRecord, error) {
	thread, err := s.repo.GetThreadForUser(ctx, threadID, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ThreadRecord{}, ErrNotFound
		}
		return ThreadRecord{}, fmt.Errorf("get thread: %w", err)
	}
	allowed, err := s.access.HasAccess(ctx, userID, thread.CompanyID)
	if err != nil {
		return ThreadRecord{}, fmt.Errorf("check company access: %w", err)
	}
	if !allowed {
		return ThreadRecord{}, ErrNotFound
	}
	return thread, nil
}

type messageCursor struct {
	Offset int `json:"offset"`
}

func encodeMessageCursor(offset int) string {
	data, _ := json.Marshal(messageCursor{Offset: offset})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeMessageCursor(value string) (*messageCursor, error) {
	if value == "" {
		return &messageCursor{}, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	var cursor messageCursor
	if err := json.Unmarshal(data, &cursor); err != nil || cursor.Offset < 0 {
		return nil, errors.New("invalid cursor")
	}
	return &cursor, nil
}
