package chat

import (
	"context"
	"sync"
	"testing"
	"time"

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
	conversationID uuid.UUID
	message        string
	history        MessagePage
}

func (c *recordingConversation) Generate(_ context.Context, _ feed.Insight, conversationID uuid.UUID, message string) (string, error) {
	c.conversationID, c.message = conversationID, message
	return StubAnswer, nil
}

func (c *recordingConversation) ListHistory(_ context.Context, _ feed.Insight, conversationID uuid.UUID, _, _ int) (MessagePage, error) {
	c.conversationID = conversationID
	return c.history, nil
}

type chatTestRepository struct {
	mu        sync.Mutex
	companyID string
	threads   map[uuid.UUID]ThreadRecord
	byOwner   map[[2]uuid.UUID]uuid.UUID
}

func newChatTestRepository() *chatTestRepository {
	return &chatTestRepository{threads: make(map[uuid.UUID]ThreadRecord), byOwner: make(map[[2]uuid.UUID]uuid.UUID)}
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

func newChatTestService(repo *chatTestRepository, companyID string, insightID uuid.UUID, conversation Conversation) *Service {
	repo.companyID = companyID
	return NewService(repo,
		&chatTestInsights{insight: feed.Insight{ID: insightID, CompanyID: companyID, MLInsightID: "ml-insight"}},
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

func TestAddMessageDelegatesConversationToMLAdapter(t *testing.T) {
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
	if conversation.conversationID != thread.ID || conversation.message != "Что это значит?" {
		t.Fatalf("conversation received id=%s message=%q", conversation.conversationID, conversation.message)
	}
	if exchange.User.Content != "Что это значит?" || exchange.Assistant.Content != StubAnswer {
		t.Fatalf("unexpected exchange: %+v", exchange)
	}
}
