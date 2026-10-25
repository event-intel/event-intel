package feed

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	agentpb "github.com/event-intel/event-intel/backend/internal/mlclient/pb"
	"github.com/google/uuid"
)

type testAccess struct {
	allowed map[string]bool
}

func (a testAccess) HasAccess(_ context.Context, _ uuid.UUID, companyID string) (bool, error) {
	return a.allowed[companyID], nil
}

type testRepository struct {
	items             map[uuid.UUID]Insight
	personalizedCache map[string]map[int]uuid.UUID
}

func (r *testRepository) PersistPersonalizedCache(_ context.Context, _ string, _ uuid.UUID, queryHash string, position int, insightID uuid.UUID) error {
	if r.personalizedCache == nil {
		r.personalizedCache = make(map[string]map[int]uuid.UUID)
	}
	if r.personalizedCache[queryHash] == nil {
		r.personalizedCache[queryHash] = make(map[int]uuid.UUID)
	}
	r.personalizedCache[queryHash][position] = insightID
	return nil
}

func (r *testRepository) ListPersonalized(_ context.Context, companyID string, _ uuid.UUID, queryHash string, offset, limit int) ([]InsightCard, bool, error) {
	cache := r.personalizedCache[queryHash]
	cards := make([]InsightCard, 0, limit+1)
	for position := offset; position < offset+limit+1; position++ {
		insightID, ok := cache[position]
		if !ok {
			break
		}
		insight, ok := r.items[insightID]
		if !ok || insight.CompanyID != companyID {
			continue
		}
		cards = append(cards, InsightCard{ID: insight.ID, CompanyID: insight.CompanyID, Title: insight.Title, Summary: insight.Summary})
	}
	hasMore := len(cards) > limit
	if hasMore {
		cards = cards[:limit]
	}
	return cards, hasMore, nil
}

func (r *testRepository) PrunePersonalizedCache(_ context.Context, _ string, _ uuid.UUID, queryHash string, maxCount int) error {
	for position := range r.personalizedCache[queryHash] {
		if position >= maxCount {
			delete(r.personalizedCache[queryHash], position)
		}
	}
	return nil
}

func (r *testRepository) Get(_ context.Context, insightID uuid.UUID) (Insight, error) {
	insight, ok := r.items[insightID]
	if !ok {
		return Insight{}, ErrNotFound
	}
	return insight, nil
}

func (r *testRepository) Upsert(_ context.Context, insight Insight) error {
	r.items[insight.ID] = insight
	return nil
}

func (r *testRepository) PruneToLimit(_ context.Context, companyID string, maxCount int) error {
	if maxCount <= 0 {
		return nil
	}
	for {
		var companyInsights []Insight
		for _, item := range r.items {
			if item.CompanyID == companyID {
				companyInsights = append(companyInsights, item)
			}
		}
		if len(companyInsights) <= maxCount {
			return nil
		}

		earliestDate := companyInsights[0].CreatedAt.Truncate(24 * time.Hour)
		latestDate := earliestDate
		for _, item := range companyInsights {
			d := item.CreatedAt.Truncate(24 * time.Hour)
			if d.Before(earliestDate) {
				earliestDate = d
			}
			if d.After(latestDate) {
				latestDate = d
			}
		}

		if earliestDate.Before(latestDate) {
			for _, item := range companyInsights {
				if item.CreatedAt.Truncate(24 * time.Hour).Equal(earliestDate) {
					delete(r.items, item.ID)
				}
			}
		} else {
			sort.Slice(companyInsights, func(i, j int) bool {
				return companyInsights[i].CreatedAt.Before(companyInsights[j].CreatedAt)
			})
			excess := len(companyInsights) - maxCount
			for i := 0; i < excess; i++ {
				delete(r.items, companyInsights[i].ID)
			}
			return nil
		}
	}
}

func (r *testRepository) ListByCompany(_ context.Context, companyID string, offset, limit int) ([]InsightCard, bool, error) {
	var companyInsights []Insight
	for _, item := range r.items {
		if item.CompanyID == companyID {
			companyInsights = append(companyInsights, item)
		}
	}
	sort.Slice(companyInsights, func(i, j int) bool {
		return companyInsights[i].CreatedAt.After(companyInsights[j].CreatedAt)
	})
	if offset > len(companyInsights) {
		return nil, false, nil
	}
	end := offset + limit
	hasMore := false
	if end < len(companyInsights) {
		hasMore = true
	} else {
		end = len(companyInsights)
	}
	slice := companyInsights[offset:end]
	cards := make([]InsightCard, len(slice))
	for i, ins := range slice {
		cards[i] = InsightCard{ID: ins.ID, CompanyID: ins.CompanyID, Title: ins.Title, Summary: ins.Summary}
	}
	return cards, hasMore, nil
}

type testMLClient struct {
	response *agentpb.PersonalizedFeedResponse
	topN     int32
	offset   int32
}

func (c *testMLClient) PersonalizedFeed(_ context.Context, _ string, _ string, topN, offset int32) (*agentpb.PersonalizedFeedResponse, error) {
	c.topN, c.offset = topN, offset
	return c.response, nil
}

func TestListPersistsInsightIdentityAndServesSecondPageFromCache(t *testing.T) {
	companyID := "U_67"
	ml := &testMLClient{response: &agentpb.PersonalizedFeedResponse{
		CompanyId: companyID,
		Insights: []*agentpb.BusinessInsight{
			{Id: "ml-1", DocumentId: "doc-1", Title: "First", EventFacts: "Fact 1"},
			{Id: "ml-2", DocumentId: "doc-2", Title: "Second", EventFacts: "Fact 2"},
		},
	}}
	repo := &testRepository{items: make(map[uuid.UUID]Insight)}
	service := NewService(repo, testAccess{allowed: map[string]bool{companyID: true}}, ml)

	page, err := service.List(context.Background(), uuid.New(), companyID, "query", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("page = %+v, want one item and a cursor", page)
	}
	if ml.topN != 2 || ml.offset != 0 {
		t.Fatalf("ML pagination = (%d, %d), want (2, 0)", ml.topN, ml.offset)
	}
	stored := repo.items[page.Items[0].ID]
	if stored.EventFacts != "Fact 1" || stored.DocumentID != "doc-1" || stored.Title != "First" {
		t.Fatalf("stored insight identity = %+v", stored)
	}
	firstPageID := page.Items[0].ID

	// Вторая страница отдаётся из персонального кеша: повторного вызова ML нет.
	// Раньше offset пробрасывался в ML и каждая страница перегенерировала ленту
	// (десятки секунд LLM на каждый «показать ещё»). Теперь ML отвечает только
	// когда кеш исчерпан — см. TestListPassesOffsetToMLWhenCacheExhausted.
	ml.response.Insights = nil // вызов ML вернул бы пустую страницу — тест бы упал
	page, err = service.List(context.Background(), uuid.New(), companyID, "query", page.NextCursor, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.NextCursor != "" {
		t.Fatalf("second page = %+v, want one cached item without cursor", page)
	}
	if ml.topN != 2 || ml.offset != 0 {
		t.Fatalf("ML was called again: pagination = (%d, %d), want untouched (2, 0)", ml.topN, ml.offset)
	}
	// Вторая страница продолжает нумерацию: это второй инсайт ML, не первый.
	if page.Items[0].ID == firstPageID {
		t.Fatal("second page repeats the first insight — pagination order broken")
	}
	stored = repo.items[page.Items[0].ID]
	if stored.EventFacts != "Fact 2" || stored.DocumentID != "doc-2" || stored.Title != "Second" {
		t.Fatalf("cached insight identity = %+v", stored)
	}
}

func TestListPassesOffsetToMLWhenCacheExhausted(t *testing.T) {
	companyID := "U_67"
	userID := uuid.New()
	cachedID := uuid.New()
	repo := &testRepository{
		items: map[uuid.UUID]Insight{
			cachedID: {ID: cachedID, CompanyID: companyID, Title: "Cached", EventFacts: "Fact 1"},
		},
		personalizedCache: map[string]map[int]uuid.UUID{
			hashQuery("query"): {0: cachedID}, // позиция 1 не закеширована
		},
	}
	ml := &testMLClient{response: &agentpb.PersonalizedFeedResponse{
		CompanyId: companyID,
		Insights: []*agentpb.BusinessInsight{
			{Id: "ml-2", DocumentId: "doc-2", Title: "Second", EventFacts: "Fact 2"},
		},
	}}
	service := NewService(repo, testAccess{allowed: map[string]bool{companyID: true}}, ml)

	cursor := encodeCursor(Cursor{Offset: 1})
	page, err := service.List(context.Background(), userID, companyID, "query", cursor, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.NextCursor != "" {
		t.Fatalf("page = %+v, want one item without cursor", page)
	}
	if ml.topN != 2 || ml.offset != 1 {
		t.Fatalf("ML pagination = (%d, %d), want (2, 1): exhausted cache must fall through to ML", ml.topN, ml.offset)
	}
	if page.Items[0].ID == cachedID {
		t.Fatal("expected freshly generated insight, got cached one")
	}
}

func TestPruneInsightsDeletesOldestDateBatch(t *testing.T) {
	repo := &testRepository{items: make(map[uuid.UUID]Insight)}
	companyID := "U_67"
	now := time.Now().UTC()
	yesterday := now.Add(-24 * time.Hour)

	// Add 5 insights on yesterday
	for i := 0; i < 5; i++ {
		id := uuid.New()
		repo.items[id] = Insight{
			ID:         id,
			CompanyID:  companyID,
			Title:      "Old",
			EventFacts: "Old fact",
			CreatedAt:  yesterday,
		}
	}

	// Add 98 insights on today
	for i := 0; i < 98; i++ {
		id := uuid.New()
		repo.items[id] = Insight{
			ID:         id,
			CompanyID:  companyID,
			Title:      "New",
			EventFacts: "New fact",
			CreatedAt:  now,
		}
	}

	// Currently 103 insights (> 100). Prune to 100.
	err := repo.PruneToLimit(context.Background(), companyID, 100)
	if err != nil {
		t.Fatal(err)
	}

	// All 5 insights from yesterday must be deleted, leaving 98 insights from today.
	if len(repo.items) != 98 {
		t.Fatalf("expected 98 insights remaining, got %d", len(repo.items))
	}
	for _, item := range repo.items {
		if item.CreatedAt.Truncate(24 * time.Hour).Equal(yesterday.Truncate(24 * time.Hour)) {
			t.Fatalf("found unexpected yesterday insight: %+v", item)
		}
	}
}

type failingMLClient struct{}

func (failingMLClient) PersonalizedFeed(context.Context, string, string, int32, int32) (*agentpb.PersonalizedFeedResponse, error) {
	return nil, errors.New("ML service unavailable")
}

func TestListFallsBackToCachedInsightsWhenMLFails(t *testing.T) {
	companyID := "U_67"
	firstID, secondID := uuid.New(), uuid.New()
	repo := &testRepository{items: map[uuid.UUID]Insight{
		firstID: {
			ID:         firstID,
			CompanyID:  companyID,
			Title:      "First cached insight",
			Summary:    "Summary of cached insight",
			EventFacts: "Facts",
			CreatedAt:  time.Now(),
		},
		secondID: {ID: secondID, CompanyID: companyID, Title: "Second cached insight", EventFacts: "Facts", CreatedAt: time.Now()},
	}}
	userID := uuid.New()
	queryHash := hashQuery("")
	_ = repo.PersistPersonalizedCache(context.Background(), companyID, userID, queryHash, 0, firstID)
	_ = repo.PersistPersonalizedCache(context.Background(), companyID, userID, queryHash, 1, secondID)
	svc := NewService(repo, testAccess{allowed: map[string]bool{companyID: true}}, failingMLClient{})

	page, err := svc.List(context.Background(), userID, companyID, "", "", 1)
	if err != nil {
		t.Fatalf("expected fallback to cached insights, got error: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != firstID || page.NextCursor == "" {
		t.Fatalf("expected first cached insight and cursor, got %+v", page)
	}

	page, err = svc.List(context.Background(), userID, companyID, "", page.NextCursor, 1)
	if err != nil {
		t.Fatalf("expected second cached page, got error: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != secondID || page.NextCursor != "" {
		t.Fatalf("expected second cached insight without cursor, got %+v", page)
	}
}

func TestListRemovesStaleCacheTailWhenMLReturnsEndOfFeed(t *testing.T) {
	companyID := "U_67"
	userID := uuid.New()
	queryHash := hashQuery("")
	repo := &testRepository{
		items: map[uuid.UUID]Insight{},
		personalizedCache: map[string]map[int]uuid.UUID{
			queryHash: {0: uuid.New(), 1: uuid.New()},
		},
	}
	ml := &testMLClient{response: &agentpb.PersonalizedFeedResponse{CompanyId: companyID}}
	service := NewService(repo, testAccess{allowed: map[string]bool{companyID: true}}, ml)

	page, err := service.List(context.Background(), userID, companyID, "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 0 || len(repo.personalizedCache[queryHash]) != 0 {
		t.Fatalf("expected empty page and cache, got page=%+v cache=%+v", page, repo.personalizedCache[queryHash])
	}
}

func TestListFallsBackToCacheWhenMLReturnsEmptySuccess(t *testing.T) {
	companyID := "U_67"
	userID := uuid.New()
	cachedID := uuid.New()
	repo := &testRepository{
		items: map[uuid.UUID]Insight{
			cachedID: {ID: cachedID, CompanyID: companyID, Title: "Cached", EventFacts: "Facts"},
		},
	}
	queryHash := hashQuery("")
	_ = repo.PersistPersonalizedCache(context.Background(), companyID, userID, queryHash, 0, cachedID)
	service := NewService(repo, testAccess{allowed: map[string]bool{companyID: true}}, &testMLClient{
		response: &agentpb.PersonalizedFeedResponse{CompanyId: companyID},
	})

	page, err := service.List(context.Background(), userID, companyID, "", "", 20)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != cachedID {
		t.Fatalf("expected cached fallback, page=%+v error=%v", page, err)
	}
}

func TestListFallsBackToCompanyInsightsWhenPersonalizedCacheIsEmpty(t *testing.T) {
	companyID := "U_67"
	storedID := uuid.New()
	repo := &testRepository{items: map[uuid.UUID]Insight{
		storedID: {ID: storedID, CompanyID: companyID, Title: "Previously generated", EventFacts: "Facts", CreatedAt: time.Now()},
	}}
	service := NewService(repo, testAccess{allowed: map[string]bool{companyID: true}}, failingMLClient{})

	page, err := service.List(context.Background(), uuid.New(), companyID, "", "", 20)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != storedID {
		t.Fatalf("expected company insight fallback, page=%+v error=%v", page, err)
	}
}

func TestListDoesNotUseCompanyFallbackForSearch(t *testing.T) {
	companyID := "U_67"
	storedID := uuid.New()
	repo := &testRepository{items: map[uuid.UUID]Insight{
		storedID: {ID: storedID, CompanyID: companyID, Title: "Unrelated", EventFacts: "Facts", CreatedAt: time.Now()},
	}}
	service := NewService(repo, testAccess{allowed: map[string]bool{companyID: true}}, failingMLClient{})

	_, err := service.List(context.Background(), uuid.New(), companyID, "specific query", "", 20)
	if err == nil {
		t.Fatal("expected ML error instead of unrelated company fallback")
	}
}

func TestListCachedPrefersMoreCompleteCompanyFeed(t *testing.T) {
	companyID := "U_67"
	userID := uuid.New()
	firstID, secondID := uuid.New(), uuid.New()
	repo := &testRepository{items: map[uuid.UUID]Insight{
		firstID:  {ID: firstID, CompanyID: companyID, Title: "First", EventFacts: "Facts", CreatedAt: time.Now()},
		secondID: {ID: secondID, CompanyID: companyID, Title: "Second", EventFacts: "Facts", CreatedAt: time.Now().Add(-time.Minute)},
	}}
	_ = repo.PersistPersonalizedCache(context.Background(), companyID, userID, hashQuery(""), 0, firstID)
	service := NewService(repo, testAccess{allowed: map[string]bool{companyID: true}}, failingMLClient{})

	page, err := service.ListCached(context.Background(), userID, companyID, "", "", 20)
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("expected complete company feed, page=%+v error=%v", page, err)
	}
}
