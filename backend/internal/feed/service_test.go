package feed

import (
	"context"
	"testing"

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
	items map[uuid.UUID]Insight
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

type testMLClient struct {
	response *agentpb.PersonalizedFeedResponse
	topN     int32
	offset   int32
}

func (c *testMLClient) PersonalizedFeed(_ context.Context, _ string, _ string, topN, offset int32) (*agentpb.PersonalizedFeedResponse, error) {
	c.topN, c.offset = topN, offset
	return c.response, nil
}

func TestListUsesMLPaginationAndPersistsInsightIdentity(t *testing.T) {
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
	if stored.MLInsightID != "ml-1" || stored.DocumentID != "doc-1" {
		t.Fatalf("stored insight identity = %+v", stored)
	}

	ml.response.Insights = []*agentpb.BusinessInsight{{Id: "ml-2", DocumentId: "doc-2", Title: "Second", EventFacts: "Fact 2"}}
	page, err = service.List(context.Background(), uuid.New(), companyID, "query", page.NextCursor, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.NextCursor != "" || ml.offset != 1 {
		t.Fatalf("second page = %+v, ML offset = %d", page, ml.offset)
	}
}
