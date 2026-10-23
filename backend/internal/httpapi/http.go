package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const MaxJSONBody = 8 << 10

func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, MaxJSONBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return false
	}
	var extra any
	return errors.Is(decoder.Decode(&extra), io.EOF)
}

func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func WriteGRPCError(w http.ResponseWriter, err error) bool {
	grpcStatus, ok := status.FromError(err)
	if !ok {
		return false
	}
	switch grpcStatus.Code() {
	case codes.InvalidArgument:
		WriteError(w, http.StatusBadRequest, "invalid_input", "ML service rejected the request")
	case codes.NotFound:
		WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
	case codes.ResourceExhausted:
		WriteError(w, http.StatusTooManyRequests, "rate_limited", "ML service capacity exceeded")
	case codes.DeadlineExceeded:
		WriteError(w, http.StatusGatewayTimeout, "ml_timeout", "ML service timed out")
	case codes.Unavailable:
		WriteError(w, http.StatusServiceUnavailable, "ml_unavailable", "ML service is unavailable")
	default:
		return false
	}
	return true
}
