package chat

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/event-intel/event-intel/backend/internal/feed"
	"github.com/google/uuid"
)

type chatTestAccess struct {
	allowed map[string]bool
}

func (a chatTestAccess) HasAccess(_ context.Context, _ uuid.UUID, companyID string) (bool, error) {
	return a.allowed[companyID], nil
}

type chatTestInsights struct {
	insight feed.Insight
}

func (p *chatTestInsights) Get(_ context.Context, _ uuid.UUID, insightID uuid.UUID) (feed.Insight, error) {
	if insightID != p.insight.ID {
		return feed.Insight{}, feed.ErrNotFound
	}
	return p.insight, nil
}

type recordingConversation struct {
	message      string
	historyCount int
}

type longConversation struct{}

func (longConversation) Generate(context.Context, feed.Insight, uuid.UUID, string, []Message) (string, error) {
	return strings.Repeat("а", MaxMessageRunes+1), nil
}

const testAnswer = "Тестовый ответ консультанта"

func (c *recordingConversation) Generate(_ context.Context, _ feed.Insight, message string, history []Message) (string, error) {
	c.message = message
	c.historyCount = len(history)
	return testAnswer, nil
}

type chatTestRepository struct {
	mu        sync.Mutex
	companyID string
	threads   map[uuid.UUID]ThreadRecord
	byOwner   map[[2]uuid.UUID]uuid.UUID
	messages  map[uuid.UUID][]Message
	locked    map[uuid.UUID]bool
}

func newChatTestRepository() *chatTestRepository {
	return &chatTestRepository{
		threads:  make(map[uuid.UUID]ThreadRecord),
		byOwner:  make(map[[2]uuid.UUID]uuid.UUID),
		messages: make(map[uuid.UUID][]Message),
		locked:   make(map[uuid.UUID]bool),
	}
}

func (r *chatTestRepository) GetOrCreateThread(_ context.Context, id, userID, insightID uuid.UUID, createdAt time.Time) (Thread, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := [2]uuid.UUID{userID, insightID}
	if existingID, ok := r.byOwner[key]; ok {
		return r.threads[existingID].Thread, false, nil
	}
	thread := Thread{ID: id, InsightID: insightID, CreatedAt: createdAt}
	r.byOwner[key] = id
	r.threads[id] = ThreadRecord{Thread: thread, CompanyID: r.companyID}
	return thread, true, nil
}

func (r *chatTestRepository) GetThreadForUser(_ context.Context, threadID, userID uuid.UUID) (ThreadRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	thread, ok := r.threads[threadID]
	if !ok || r.byOwner[[2]uuid.UUID{userID, thread.InsightID}] != threadID {
		return ThreadRecord{}, ErrNotFound
	}
	return thread, nil
}

func (r *chatTestRepository) ListMessages(_ context.Context, threadID uuid.UUID, offset, limit int) ([]Message, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := r.messages[threadID]
	if offset >= len(all) {
		return []Message{}, false, nil
	}
	end := offset + limit
	hasMore := false
	if end < len(all) {
		hasMore = true
	} else {
		end = len(all)
	}
	res := make([]Message, end-offset)
	copy(res, all[offset:end])
	return res, hasMore, nil
}

func (r *chatTestRepository) SaveMessage(_ context.Context, msg Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.messages[msg.ThreadID] = append(r.messages[msg.ThreadID], msg)
	return nil
}

func (r *chatTestRepository) CountMessages(_ context.Context, threadID uuid.UUID) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.messages[threadID]), nil
}

func (r *chatTestRepository) LockThread(_ context.Context, threadID uuid.UUID) (ThreadMessageLease, bool, error) {
	r.mu.Lock()
	if r.locked[threadID] {
		r.mu.Unlock()
		return nil, false, nil
	}
	r.locked[threadID] = true
	r.mu.Unlock()

	return &chatTestMessageLease{repo: r, threadID: threadID}, true, nil
}

type chatTestMessageLease struct {
	repo     *chatTestRepository
	threadID uuid.UUID
	once     sync.Once
}

func (l *chatTestMessageLease) CountMessages(ctx context.Context) (int, error) {
	return l.repo.CountMessages(ctx, l.threadID)
}

func (l *chatTestMessageLease) ListMessages(ctx context.Context, offset, limit int) ([]Message, bool, error) {
	return l.repo.ListMessages(ctx, l.threadID, offset, limit)
}

func (l *chatTestMessageLease) SaveExchange(ctx context.Context, userMsg, assistantMsg Message) error {
	return l.repo.SaveExchange(ctx, userMsg, assistantMsg)
}

func (l *chatTestMessageLease) Release() {
	l.once.Do(func() {
		l.repo.mu.Lock()
		delete(l.repo.locked, l.threadID)
		l.repo.mu.Unlock()
	})
}

func newChatTestService(repo *chatTestRepository, companyID string, insightID uuid.UUID, conversation Conversation) *Service {
	repo.companyID = companyID
	return NewService(repo,
		&chatTestInsights{insight: feed.Insight{ID: insightID, CompanyID: companyID, Title: "Test Insight", EventFacts: "Some facts"}},
		chatTestAccess{allowed: map[string]bool{companyID: true}}, conversation)
}

func TestRepeatedChatCreationReturnsSameThread(t *testing.T) {
	repo := newChatTestRepository()
	companyID, insightID, userID := "U_67", uuid.New(), uuid.New()
	service := newChatTestService(repo, companyID, insightID, &recordingConversation{})
	first, created, err := service.GetOrCreate(context.Background(), userID, insightID)
	if err != nil || !created {
		t.Fatalf("first creation: thread = %+v, created = %v, error = %v", first, created, err)
	}
	second, created, err := service.GetOrCreate(context.Background(), userID, insightID)
	if err != nil || created || second.ID != first.ID {
		t.Fatalf("second creation: thread = %+v, created = %v, error = %v", second, created, err)
	}
}

func TestAddMessageDelegatesAndSavesToBackendDB(t *testing.T) {
	repo := newChatTestRepository()
	companyID, insightID, userID := "U_67", uuid.New(), uuid.New()
	conversation := &recordingConversation{}
	service := newChatTestService(repo, companyID, insightID, conversation)
	thread, _, err := service.GetOrCreate(context.Background(), userID, insightID)
	if err != nil {
		t.Fatal(err)
	}
	exchange, err := service.AddMessage(context.Background(), userID, thread.ID, "  Что это значит?  ")
	if err != nil {
		t.Fatal(err)
	}
	if conversation.message != "Что это значит?" {
		t.Fatalf("conversation received message=%q", conversation.message)
	}
	if exchange.User.Content != "Что это значит?" || exchange.Assistant.Content != testAnswer {
		t.Fatalf("unexpected exchange: %+v", exchange)
	}

	// Verify messages saved in Backend DB repository
	page, err := service.ListMessages(context.Background(), userID, thread.ID, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("expected 2 messages in repository, got %d", len(page.Items))
	}
	if page.Items[0].Role != "user" || page.Items[0].Content != "Что это значит?" {
		t.Fatalf("unexpected user message: %+v", page.Items[0])
	}
	if page.Items[1].Role != "assistant" || page.Items[1].Content != testAnswer {
		t.Fatalf("unexpected assistant message: %+v", page.Items[1])
	}

	// Second message passes history to conversation
	_, err = service.AddMessage(context.Background(), userID, thread.ID, "Второй вопрос")
	if err != nil {
		t.Fatal(err)
	}
	if conversation.historyCount != 2 {
		t.Fatalf("expected 2 history messages passed to conversation, got %d", conversation.historyCount)
	}
}

func TestAddMessageEnforces20MessageLimit(t *testing.T) {
	repo := newChatTestRepository()
	companyID, insightID, userID := "U_67", uuid.New(), uuid.New()
	conversation := &recordingConversation{}
	service := newChatTestService(repo, companyID, insightID, conversation)
	thread, _, err := service.GetOrCreate(context.Background(), userID, insightID)
	if err != nil {
		t.Fatal(err)
	}

	// Send 10 exchanges = 20 messages (10 user + 10 assistant)
	for i := 0; i < 10; i++ {
		_, err := service.AddMessage(context.Background(), userID, thread.ID, "Вопрос")
		if err != nil {
			t.Fatalf("unexpected error on message %d: %v", i+1, err)
		}
	}

	// 11th message must be rejected because count is 20
	_, err = service.AddMessage(context.Background(), userID, thread.ID, "21-е сообщение")
	if !errors.Is(err, ErrMessageLimitReached) {
		t.Fatalf("expected ErrMessageLimitReached, got %v", err)
	}

	// Verify only 20 messages in repository
	count, _ := repo.CountMessages(context.Background(), thread.ID)
	if count != 20 {
		t.Fatalf("expected exactly 20 messages, got %d", count)
	}
}

func TestAddMessageAcceptsGeneratedAnswerLongerThanUserLimit(t *testing.T) {
	repo := newChatTestRepository()
	companyID, insightID, userID := "U_67", uuid.New(), uuid.New()
	service := newChatTestService(repo, companyID, insightID, longConversation{})
	thread, _, err := service.GetOrCreate(context.Background(), userID, insightID)
	if err != nil {
		t.Fatal(err)
	}

	exchange, err := service.AddMessage(context.Background(), userID, thread.ID, "Вопрос")
	if err != nil {
		t.Fatalf("expected a valid long generated answer, got %v", err)
	}
	if utf8.RuneCountInString(exchange.Assistant.Content) != MaxMessageRunes+1 {
		t.Fatalf("unexpected generated answer length")
	}
}
