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
	pbInsight *agentpb.BusinessInsight
	history   []*agentpb.ChatMessage
}

func (s *chatRPCStub) SendChatMessage(_ context.Context, _, insightID, _, _, _ string, insight *agentpb.BusinessInsight, history []*agentpb.ChatMessage) (*agentpb.ChatQueryResponse, error) {
	s.insightID = insightID
	s.pbInsight = insight
	s.history = history
	return &agentpb.ChatQueryResponse{Role: "assistant", Content: "answer", InsightId: insightID}, nil
}

func TestMLConversationPassesFullInsightAndHistory(t *testing.T) {
	client := &chatRPCStub{}
	conversation := NewMLConversation(client)
	insightID := uuid.New()
	insight := feed.Insight{
		ID:         insightID,
		CompanyID:  "company",
		DocumentID: "document",
		Title:      "Test Title",
		EventFacts: "Facts here",
	}
	history := []Message{
		{ID: uuid.New(), Role: "user", Content: "prev question"},
		{ID: uuid.New(), Role: "assistant", Content: "prev answer"},
	}

	ans, err := conversation.Generate(context.Background(), insight, uuid.New(), "new question", history)
	if err != nil {
		t.Fatal(err)
	}
	if ans != "answer" {
		t.Fatalf("expected answer, got %s", ans)
	}
	if client.insightID != insightID.String() {
		t.Fatalf("chat insight ID = %q, want %s", client.insightID, insightID.String())
	}
	if client.pbInsight == nil || client.pbInsight.Title != "Test Title" {
		t.Fatalf("expected pbInsight with title 'Test Title', got %+v", client.pbInsight)
	}
	if len(client.history) != 2 || client.history[0].Content != "prev question" {
		t.Fatalf("expected 2 history messages, got %+v", client.history)
	}
}
