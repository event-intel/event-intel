package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/event-intel/event-intel/backend/internal/feed"
	agentpb "github.com/event-intel/event-intel/backend/internal/mlclient/pb"
	"github.com/google/uuid"
)

type ChatRPC interface {
	SendChatMessage(context.Context, string, string, string, string, string) (*agentpb.ChatQueryResponse, error)
	GetChatHistory(context.Context, string, string, string, int32, int32) (*agentpb.ChatHistoryResponse, error)
}

type MLConversation struct {
	client ChatRPC
}

func NewMLConversation(client ChatRPC) *MLConversation {
	return &MLConversation{client: client}
}

func (c *MLConversation) Generate(ctx context.Context, insight feed.Insight, conversationID uuid.UUID, message string) (string, error) {
	response, err := c.client.SendChatMessage(ctx, insight.CompanyID, insight.MLInsightID, insight.DocumentID, conversationID.String(), message)
	if err != nil {
		return "", err
	}
	if response == nil || strings.TrimSpace(response.Content) == "" {
		return "", fmt.Errorf("ML chat returned an empty response")
	}
	if response.CompanyId != "" && response.CompanyId != insight.CompanyID {
		return "", fmt.Errorf("ML chat returned a different company")
	}
	if response.InsightId != "" && response.InsightId != insight.MLInsightID {
		return "", fmt.Errorf("ML chat returned a different insight")
	}
	return response.Content, nil
}

func (c *MLConversation) ListHistory(ctx context.Context, insight feed.Insight, conversationID uuid.UUID, offset, limit int) (MessagePage, error) {
	response, err := c.client.GetChatHistory(ctx, insight.CompanyID, insight.MLInsightID, conversationID.String(), int32(limit), int32(offset))
	if err != nil {
		return MessagePage{}, err
	}
	if response == nil {
		return MessagePage{}, fmt.Errorf("ML chat history response is empty")
	}
	page := MessagePage{Items: make([]Message, 0, len(response.Items))}
	for _, item := range response.Items {
		if item == nil || strings.TrimSpace(item.Id) == "" {
			return MessagePage{}, fmt.Errorf("ML chat history contains a message without id")
		}
		if item.Role != "user" && item.Role != "assistant" {
			return MessagePage{}, fmt.Errorf("ML chat history contains an invalid role")
		}
		messageID, err := uuid.Parse(item.Id)
		if err != nil {
			messageID = uuid.NewSHA1(uuid.NameSpaceURL, []byte(conversationID.String()+":"+item.Id))
		}
		page.Items = append(page.Items, Message{
			ID:        messageID,
			ThreadID:  conversationID,
			Role:      item.Role,
			Content:   item.Content,
			CreatedAt: time.UnixMilli(item.CreatedAtUnixMs).UTC(),
		})
	}
	if response.HasMore {
		if int(response.NextOffset) <= offset {
			return MessagePage{}, fmt.Errorf("ML chat history returned a non-advancing offset")
		}
		page.NextCursor = encodeMessageCursor(int(response.NextOffset))
	}
	return page, nil
}
