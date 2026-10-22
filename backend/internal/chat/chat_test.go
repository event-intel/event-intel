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
	allowed map[uuid.UUID]bool
}

func (a chatTestAccess) HasAccess(_ context.Context, _ uuid.UUID, companyID uuid.UUID) (bool, error) {
	return a.allowed[companyID], nil
}

type chatTestInsights struct {
	mu      sync.Mutex
	insight feed.Insight
	roles   []string
}

func (p *chatTestInsights) GetForRoles(_ context.Context, _ uuid.UUID, insightID uuid.UUID, roles []string) (feed.Insight, error) {
	p.mu.Lock()
	p.roles = append([]string(nil), roles...)
	insight := p.insight
	p.mu.Unlock()
	if insightID != insight.ID {
		return feed.Insight{}, feed.ErrNotFound
	}
	return insight, nil
}

func (p *chatTestInsights) recordedRoles() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.roles...)
}

type recordingGenerator struct {
	history []Message
	message string
}

func (g *recordingGenerator) Generate(_ context.Context, _ feed.Insight, history []Message, message string) (string, error) {
	g.history = append([]Message(nil), history...)
	g.message = message
	return StubAnswer, nil
}

type chatTestRepository struct {
	mu        sync.Mutex
	companyID uuid.UUID
	threads   map[uuid.UUID]ThreadRecord
	byOwner   map[[2]uuid.UUID]uuid.UUID
	messages  map[uuid.UUID][]Message
}

func newChatTestRepository() *chatTestRepository {
	return &chatTestRepository{
		threads: make(map[uuid.UUID]ThreadRecord), byOwner: make(map[[2]uuid.UUID]uuid.UUID),
		messages: make(map[uuid.UUID][]Message),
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

func (r *chatTestRepository) ListMessages(_ context.Context, threadID uuid.UUID, _ *MessageCursor, limit int) ([]Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	messages := append([]Message(nil), r.messages[threadID]...)
	if len(messages) > limit {
		messages = messages[:limit]
	}
	return messages, nil
}

func (r *chatTestRepository) ListAllMessages(_ context.Context, threadID uuid.UUID) ([]Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Message(nil), r.messages[threadID]...), nil
}

func (r *chatTestRepository) AddExchange(_ context.Context, exchange Exchange) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.messages[exchange.User.ThreadID] = append(r.messages[exchange.User.ThreadID], exchange.User, exchange.Assistant)
	return nil
}

func newChatTestService(repo *chatTestRepository, companyID, insightID uuid.UUID) *Service {
	repo.companyID = companyID
	return NewService(repo,
		&chatTestInsights{insight: feed.Insight{ID: insightID, CompanyID: companyID}},
		chatTestAccess{allowed: map[uuid.UUID]bool{companyID: true}}, StubAnswerGenerator{})
}

func TestRepeatedChatCreationReturnsSameThread(t *testing.T) {
	repo := newChatTestRepository()
	companyID, insightID, userID := uuid.New(), uuid.New(), uuid.New()
	service := newChatTestService(repo, companyID, insightID)
	first, created, err := service.GetOrCreate(context.Background(), userID, insightID, nil)
	if err != nil || !created {
		t.Fatalf("first creation: thread = %+v, created = %v, error = %v", first, created, err)
	}
	second, created, err := service.GetOrCreate(context.Background(), userID, insightID, nil)
	if err != nil || created || second.ID != first.ID {
		t.Fatalf("second creation: thread = %+v, created = %v, error = %v", second, created, err)
	}
}

func TestConcurrentChatCreationReturnsSameThread(t *testing.T) {
	repo := newChatTestRepository()
	companyID, insightID, userID := uuid.New(), uuid.New(), uuid.New()
	service := newChatTestService(repo, companyID, insightID)
	const calls = 10
	ids := make(chan uuid.UUID, calls)
	created := make(chan bool, calls)
	errs := make(chan error, calls)
	var group sync.WaitGroup
	for range calls {
		group.Add(1)
		go func() {
			defer group.Done()
			thread, wasCreated, err := service.GetOrCreate(context.Background(), userID, insightID, nil)
			ids <- thread.ID
			created <- wasCreated
			errs <- err
		}()
	}
	group.Wait()
	close(ids)
	close(created)
	close(errs)

	var firstID uuid.UUID
	for id := range ids {
		if firstID == uuid.Nil {
			firstID = id
		}
		if id != firstID {
			t.Fatalf("concurrent creation returned IDs %s and %s", firstID, id)
		}
	}
	createdCount := 0
	for wasCreated := range created {
		if wasCreated {
			createdCount++
		}
	}
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if createdCount != 1 {
		t.Fatalf("created count = %d, want 1", createdCount)
	}
}

func TestForeignChatIsNotAccessible(t *testing.T) {
	repo := newChatTestRepository()
	companyID, insightID, ownerID := uuid.New(), uuid.New(), uuid.New()
	service := newChatTestService(repo, companyID, insightID)
	thread, _, err := service.GetOrCreate(context.Background(), ownerID, insightID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ListMessages(context.Background(), uuid.New(), thread.ID, "", 20, nil); err != ErrNotFound {
		t.Fatalf("foreign chat error = %v, want not found", err)
	}
}

func TestMessageAndStubAnswerAreSaved(t *testing.T) {
	repo := newChatTestRepository()
	companyID, insightID, userID := uuid.New(), uuid.New(), uuid.New()
	service := newChatTestService(repo, companyID, insightID)
	generator := &recordingGenerator{}
	service.generator = generator
	thread, _, err := service.GetOrCreate(context.Background(), userID, insightID, nil)
	if err != nil {
		t.Fatal(err)
	}
	exchange, err := service.AddMessage(context.Background(), userID, thread.ID, "  Что это значит?  ", nil)
	if err != nil {
		t.Fatal(err)
	}
	if exchange.User.Content != "Что это значит?" || exchange.Assistant.Content != StubAnswer {
		t.Fatalf("unexpected exchange: %+v", exchange)
	}
	if len(generator.history) != 0 || generator.message != "Что это значит?" {
		t.Fatalf("generator history = %+v, message = %q", generator.history, generator.message)
	}
	if !exchange.Assistant.CreatedAt.After(exchange.User.CreatedAt) {
		t.Fatalf("assistant must sort after user: %+v", exchange)
	}
	if messages := repo.messages[thread.ID]; len(messages) != 2 || messages[0].Role != "user" || messages[1].Role != "assistant" {
		t.Fatalf("saved messages = %+v", messages)
	}
}

func TestModeratorRolesReachInsightProviderAndBypassMembership(t *testing.T) {
	repo := newChatTestRepository()
	companyID, insightID, userID := uuid.New(), uuid.New(), uuid.New()
	repo.companyID = companyID
	insights := &chatTestInsights{insight: feed.Insight{ID: insightID, CompanyID: companyID}}
	service := NewService(repo, insights,
		chatTestAccess{allowed: map[uuid.UUID]bool{}}, StubAnswerGenerator{})
	roles := []string{"service_lawyer"}

	thread, _, err := service.GetOrCreate(context.Background(), userID, insightID, roles)
	if err != nil {
		t.Fatalf("moderator chat creation: %v", err)
	}
	if recordedRoles := insights.recordedRoles(); len(recordedRoles) != 1 || recordedRoles[0] != roles[0] {
		t.Fatalf("insight provider roles = %v, want %v", recordedRoles, roles)
	}
	if _, err := service.ListMessages(context.Background(), userID, thread.ID, "", 20, roles); err != nil {
		t.Fatalf("moderator message listing: %v", err)
	}
	if _, err := service.AddMessage(context.Background(), userID, thread.ID, "Вопрос", roles); err != nil {
		t.Fatalf("moderator message creation: %v", err)
	}
	if recordedRoles := insights.recordedRoles(); len(recordedRoles) != 1 || recordedRoles[0] != roles[0] {
		t.Fatalf("insight provider roles after message = %v, want %v", recordedRoles, roles)
	}
}
