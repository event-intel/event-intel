package feed

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
)

type testAccess struct {
	allowed map[uuid.UUID]bool
}

func (a testAccess) HasAccess(_ context.Context, _ uuid.UUID, companyID uuid.UUID) (bool, error) {
	return a.allowed[companyID], nil
}

type testRepository struct {
	items map[uuid.UUID][]InsightCard
}

func (r testRepository) ListByCompany(_ context.Context, companyID uuid.UUID, cursor *Cursor, limit int, _ bool) ([]InsightCard, error) {
	items := append([]InsightCard(nil), r.items[companyID]...)
	sort.Slice(items, func(i, j int) bool {
		if items[i].PublishedAt.Equal(items[j].PublishedAt) {
			return items[i].ID.String() > items[j].ID.String()
		}
		return items[i].PublishedAt.After(items[j].PublishedAt)
	})
	filtered := make([]InsightCard, 0, len(items))
	for _, item := range items {
		if cursor != nil && !item.PublishedAt.Before(cursor.PublishedAt) &&
			!(item.PublishedAt.Equal(cursor.PublishedAt) && item.ID.String() < cursor.ID.String()) {
			continue
		}
		filtered = append(filtered, item)
	}
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return filtered, nil
}

func (r testRepository) Get(_ context.Context, insightID uuid.UUID, _ bool) (Insight, error) {
	for _, items := range r.items {
		for _, item := range items {
			if item.ID == insightID {
				return Insight{ID: item.ID, CompanyID: item.CompanyID}, nil
			}
		}
	}
	return Insight{}, ErrNotFound
}

func (testRepository) Hide(context.Context, uuid.UUID, uuid.UUID, string) error { return nil }

func (testRepository) Unhide(context.Context, uuid.UUID) error { return nil }

func (testRepository) ListHidden(context.Context, *HiddenCursor, int) ([]HiddenInsight, error) {
	return nil, nil
}

func TestFeedIsIsolatedByCompany(t *testing.T) {
	userID := uuid.New()
	companyA, companyB := uuid.New(), uuid.New()
	itemA := InsightCard{ID: uuid.New(), CompanyID: companyA, PublishedAt: time.Now()}
	itemB := InsightCard{ID: uuid.New(), CompanyID: companyB, PublishedAt: time.Now()}
	service := NewService(testRepository{items: map[uuid.UUID][]InsightCard{
		companyA: {itemA}, companyB: {itemB},
	}}, testAccess{allowed: map[uuid.UUID]bool{companyA: true}})

	page, err := service.List(context.Background(), userID, companyA, nil, "", 20)
	if err != nil || len(page.Items) != 1 || page.Items[0].CompanyID != companyA {
		t.Fatalf("company A page = %+v, error = %v", page, err)
	}
	if _, err := service.List(context.Background(), userID, companyB, nil, "", 20); err != ErrNotFound {
		t.Fatalf("company B error = %v, want not found", err)
	}
}

func TestFeedCursorWithEqualPublishedAt(t *testing.T) {
	companyID := uuid.New()
	publishedAt := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	ids := []uuid.UUID{
		uuid.MustParse("00000000-0000-0000-0000-000000000003"),
		uuid.MustParse("00000000-0000-0000-0000-000000000002"),
		uuid.MustParse("00000000-0000-0000-0000-000000000001"),
	}
	items := make([]InsightCard, 0, len(ids))
	for _, id := range ids {
		items = append(items, InsightCard{ID: id, CompanyID: companyID, PublishedAt: publishedAt})
	}
	service := NewService(testRepository{items: map[uuid.UUID][]InsightCard{companyID: items}},
		testAccess{allowed: map[uuid.UUID]bool{companyID: true}})

	first, err := service.List(context.Background(), uuid.New(), companyID, nil, "", 2)
	if err != nil || len(first.Items) != 2 || first.NextCursor == "" {
		t.Fatalf("first page = %+v, error = %v", first, err)
	}
	second, err := service.List(context.Background(), uuid.New(), companyID, nil, first.NextCursor, 2)
	if err != nil || len(second.Items) != 1 || second.Items[0].ID != ids[2] {
		t.Fatalf("second page = %+v, error = %v", second, err)
	}
}
