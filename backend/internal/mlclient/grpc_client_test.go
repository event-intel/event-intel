package mlclient

import (
	"context"
	"net"
	"testing"

	agentpb "github.com/event-intel/event-intel/backend/internal/mlclient/pb"
	"google.golang.org/grpc"
)

type testAgentServer struct {
	agentpb.UnimplementedAgentServiceServer
	feedRequest    *agentpb.PersonalizedFeedRequest
	chatRequest    *agentpb.ChatQueryRequest
	historyRequest *agentpb.ChatHistoryRequest
	traceRequest   *agentpb.TraceRequest
}

func (s *testAgentServer) GeneratePersonalizedFeed(_ context.Context, request *agentpb.PersonalizedFeedRequest) (*agentpb.PersonalizedFeedResponse, error) {
	s.feedRequest = request
	return &agentpb.PersonalizedFeedResponse{CompanyId: request.CompanyId}, nil
}

func (s *testAgentServer) SendChatMessage(_ context.Context, request *agentpb.ChatQueryRequest) (*agentpb.ChatQueryResponse, error) {
	s.chatRequest = request
	return &agentpb.ChatQueryResponse{Role: "assistant", Content: "answer"}, nil
}

func (s *testAgentServer) GetChatHistory(_ context.Context, request *agentpb.ChatHistoryRequest) (*agentpb.ChatHistoryResponse, error) {
	s.historyRequest = request
	return &agentpb.ChatHistoryResponse{}, nil
}

func (s *testAgentServer) GetExecutionTrace(_ context.Context, request *agentpb.TraceRequest) (*agentpb.TraceResponse, error) {
	s.traceRequest = request
	return &agentpb.TraceResponse{TraceId: request.TraceId}, nil
}

func TestClientSendsAgentContractFields(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	agent := &testAgentServer{}
	agentpb.RegisterAgentServiceServer(server, agent)
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(server.Stop)

	client, err := NewClient(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	if _, err := client.PersonalizedFeed(ctx, "company", "query", 21, 40); err != nil {
		t.Fatal(err)
	}
	if agent.feedRequest.GetCompanyId() != "company" || agent.feedRequest.GetUserQuery() != "query" || agent.feedRequest.GetTopN() != 21 || agent.feedRequest.GetOffset() != 40 {
		t.Fatalf("feed request = %+v", agent.feedRequest)
	}

	if _, err := client.SendChatMessage(ctx, "company", "insight", "document", "conversation", "message"); err != nil {
		t.Fatal(err)
	}
	if agent.chatRequest.GetInsightId() != "insight" || agent.chatRequest.GetDocumentId() != "document" || agent.chatRequest.GetConversationId() != "conversation" {
		t.Fatalf("chat request = %+v", agent.chatRequest)
	}

	if _, err := client.GetChatHistory(ctx, "company", "insight", "conversation", 50, 10); err != nil {
		t.Fatal(err)
	}
	if agent.historyRequest.GetLimit() != 50 || agent.historyRequest.GetOffset() != 10 {
		t.Fatalf("history request = %+v", agent.historyRequest)
	}

	if _, err := client.GetExecutionTrace(ctx, "trace"); err != nil {
		t.Fatal(err)
	}
	if agent.traceRequest.GetTraceId() != "trace" {
		t.Fatalf("trace request = %+v", agent.traceRequest)
	}
}
