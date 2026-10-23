package chat

import (
	"context"
	"testing"

	"github.com/event-intel/event-intel/backend/internal/feed"
	agentpb "github.com/event-intel/event-intel/backend/internal/mlclient/pb"
	"github.com/google/uuid"
)

type chatRPCStub struct {
	insightID string
}

func (s *chatRPCStub) SendChatMessage(_ context.Context, _, insightID, _, _, _ string) (*agentpb.ChatQueryResponse, error) {
	s.insightID = insightID
	return &agentpb.ChatQueryResponse{Role: "assistant", Content: "answer", InsightId: insightID}, nil
}

func (s *chatRPCStub) GetChatHistory(_ context.Context, _, insightID, _ string, _, _ int32) (*agentpb.ChatHistoryResponse, error) {
	s.insightID = insightID
	return &agentpb.ChatHistoryResponse{Items: []*agentpb.ChatHistoryMessage{{Id: "message-1", Role: "user", Content: "question", CreatedAtUnixMs: 1000}}}, nil
}

func TestMLConversationUsesOriginalMLInsightID(t *testing.T) {
	client := &chatRPCStub{}
	conversation := NewMLConversation(client)
	insight := feed.Insight{ID: uuid.New(), CompanyID: "company", MLInsightID: "ml-insight", DocumentID: "document"}

	if _, err := conversation.Generate(context.Background(), insight, uuid.New(), "question"); err != nil {
		t.Fatal(err)
	}
	if client.insightID != "ml-insight" {
		t.Fatalf("chat insight ID = %q", client.insightID)
	}

	page, err := conversation.ListHistory(context.Background(), insight, uuid.New(), 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if client.insightID != "ml-insight" || len(page.Items) != 1 {
		t.Fatalf("history page = %+v, insight ID = %q", page, client.insightID)
	}
}
