package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/event-intel/event-intel/backend/internal/feed"
	agentpb "github.com/event-intel/event-intel/backend/internal/mlclient/pb"
	"github.com/google/uuid"
)

type ChatRPC interface {
	SendChatMessage(ctx context.Context, companyID, insightID, documentID, conversationID, message string, insight *agentpb.BusinessInsight, history []*agentpb.ChatMessage) (*agentpb.ChatQueryResponse, error)
}

type MLConversation struct {
	client ChatRPC
}

func NewMLConversation(client ChatRPC) *MLConversation {
	return &MLConversation{client: client}
}

func (c *MLConversation) Generate(ctx context.Context, insight feed.Insight, conversationID uuid.UUID, message string, history []Message) (string, error) {
	pbInsight := insightToProto(insight)
	pbHistory := make([]*agentpb.ChatMessage, 0, len(history))
	for _, h := range history {
		pbHistory = append(pbHistory, &agentpb.ChatMessage{
			Role:    h.Role,
			Content: h.Content,
		})
	}

	response, err := c.client.SendChatMessage(
		ctx,
		insight.CompanyID,
		insight.ID.String(),
		insight.DocumentID,
		conversationID.String(),
		message,
		pbInsight,
		pbHistory,
	)
	if err != nil {
		return "", err
	}
	if response == nil || strings.TrimSpace(response.Content) == "" {
		return "", fmt.Errorf("ML chat returned an empty response")
	}
	if response.CompanyId != "" && response.CompanyId != insight.CompanyID {
		return "", fmt.Errorf("ML chat returned a different company")
	}
	if response.InsightId != "" && response.InsightId != insight.ID.String() {
		return "", fmt.Errorf("ML chat returned a different insight")
	}
	return response.Content, nil
}

func insightToProto(ins feed.Insight) *agentpb.BusinessInsight {
	pb := &agentpb.BusinessInsight{
		Id:                     ins.ID.String(),
		DocumentId:             ins.DocumentID,
		Title:                  ins.Title,
		EventFacts:             ins.EventFacts,
		RelevanceReason:        ins.RelevanceReason,
		PotentialRisks:         ins.PotentialRisks,
		PotentialOpportunities: ins.PotentialOpportunities,
		AlfaBankPosition:       ins.AlfaBankPosition,
		RelevanceScore:         ins.RelevanceScore,
		TraceId:                ins.AgentTraceID,
	}
	if len(ins.RecommendedActions) > 0 {
		var actions []string
		_ = json.Unmarshal(ins.RecommendedActions, &actions)
		pb.RecommendedActions = actions
	}
	if len(ins.BankProductOffers) > 0 {
		var offers []*agentpb.BankProductOffer
		_ = json.Unmarshal(ins.BankProductOffers, &offers)
		pb.BankProductOffers = offers
	}
	if len(ins.SourcesGrounding) > 0 {
		var sources []*agentpb.SourceGrounding
		_ = json.Unmarshal(ins.SourcesGrounding, &sources)
		pb.SourcesGrounding = sources
	}
	if len(ins.RankingFeatures) > 0 {
		var features map[string]float64
		_ = json.Unmarshal(ins.RankingFeatures, &features)
		pb.RankingFeatures = features
	}
	return pb
}
