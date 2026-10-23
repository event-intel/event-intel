package mlclient

import (
	"context"
	"fmt"
	"time"

	agentpb "github.com/event-intel/event-intel/backend/internal/mlclient/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const DefaultRPCTimeout = 120 * time.Second

type Client struct {
	connection *grpc.ClientConn
	service    agentpb.AgentServiceClient
	timeout    time.Duration
}

func NewClient(target string) (*Client, error) {
	if target == "" {
		return nil, fmt.Errorf("ML_GRPC_ADDR is required")
	}
	connection, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("create ML gRPC connection: %w", err)
	}
	return &Client{
		connection: connection,
		service:    agentpb.NewAgentServiceClient(connection),
		timeout:    DefaultRPCTimeout,
	}, nil
}

func (c *Client) Close() error {
	if c.connection != nil {
		return c.connection.Close()
	}
	return nil
}

func (c *Client) PersonalizedFeed(ctx context.Context, companyID, query string, topN, offset int32) (*agentpb.PersonalizedFeedResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	response, err := c.service.GeneratePersonalizedFeed(ctx, &agentpb.PersonalizedFeedRequest{
		CompanyId: companyID,
		UserQuery: query,
		TopN:      topN,
		Offset:    offset,
	})
	if err != nil {
		return nil, fmt.Errorf("generate personalized feed: %w", err)
	}
	return response, nil
}

func (c *Client) SendChatMessage(
	ctx context.Context,
	companyID, insightID, documentID, conversationID, message string,
	insight *agentpb.BusinessInsight,
	history []*agentpb.ChatMessage,
) (*agentpb.ChatQueryResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	response, err := c.service.SendChatMessage(ctx, &agentpb.ChatQueryRequest{
		CompanyId:      companyID,
		InsightId:      insightID,
		Message:        message,
		ConversationId: conversationID,
		DocumentId:     documentID,
		Insight:        insight,
		History:        history,
	})
	if err != nil {
		return nil, fmt.Errorf("send ML chat message: %w", err)
	}
	return response, nil
}

func (c *Client) GetChatHistory(ctx context.Context, companyID, insightID, conversationID string, limit, offset int32) (*agentpb.ChatHistoryResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	response, err := c.service.GetChatHistory(ctx, &agentpb.ChatHistoryRequest{
		CompanyId:      companyID,
		InsightId:      insightID,
		ConversationId: conversationID,
		Limit:          limit,
		Offset:         offset,
	})
	if err != nil {
		return nil, fmt.Errorf("get ML chat history: %w", err)
	}
	return response, nil
}

func (c *Client) GetExecutionTrace(ctx context.Context, traceID string) (*agentpb.TraceResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	response, err := c.service.GetExecutionTrace(ctx, &agentpb.TraceRequest{TraceId: traceID})
	if err != nil {
		return nil, fmt.Errorf("get ML execution trace: %w", err)
	}
	return response, nil
}
