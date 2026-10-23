package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestWriteGRPCErrorHandlesWrappedStatus(t *testing.T) {
	recorder := httptest.NewRecorder()
	err := fmt.Errorf("request feed: %w", status.Error(codes.Unavailable, "offline"))
	if !WriteGRPCError(recorder, err) {
		t.Fatal("wrapped gRPC status was not handled")
	}
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
}
