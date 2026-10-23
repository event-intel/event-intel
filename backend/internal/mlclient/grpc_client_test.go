package mlclient

import (
	"context"
	"net"
	"testing"

	agentpb "github.com/event-intel/event-intel/backend/internal/mlclient/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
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
	buffer := 1024 * 1024
	listener := bufconn.Listen(buffer)
	server := grpc.NewServer()
	agent := &testAgentServer{}
	agentpb.RegisterAgentServiceServer(server, agent)
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough://bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	client := &Client{
		connection: conn,
		service:    agentpb.NewAgentServiceClient(conn),
		timeout:    DefaultRPCTimeout,
	}
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	if _, err := client.PersonalizedFeed(ctx, "company", "query", 21, 40); err != nil {
		t.Fatal(err)
	}
	if agent.feedRequest.GetCompanyId() != "company" || agent.feedRequest.GetUserQuery() != "query" || agent.feedRequest.GetTopN() != 21 || agent.feedRequest.GetOffset() != 40 {
		t.Fatalf("feed request = %+v", agent.feedRequest)
	}

	testInsight := &agentpb.BusinessInsight{Title: "Macro Alert", EventFacts: "Key rate unchanged"}
	testHistory := []*agentpb.ChatMessage{{Role: "user", Content: "previous question"}}

	if _, err := client.SendChatMessage(ctx, "company", "insight", "document", "conversation", "message", testInsight, testHistory); err != nil {
		t.Fatal(err)
	}
	if agent.chatRequest.GetInsightId() != "insight" || agent.chatRequest.GetDocumentId() != "document" || agent.chatRequest.GetConversationId() != "conversation" {
		t.Fatalf("chat request = %+v", agent.chatRequest)
	}
	if agent.chatRequest.GetInsight().GetTitle() != "Macro Alert" {
		t.Fatalf("insight title = %q, want 'Macro Alert'", agent.chatRequest.GetInsight().GetTitle())
	}
	if len(agent.chatRequest.GetHistory()) != 1 || agent.chatRequest.GetHistory()[0].Content != "previous question" {
		t.Fatalf("history = %+v", agent.chatRequest.GetHistory())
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
