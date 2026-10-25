package chat

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/event-intel/event-intel/backend/internal/auth"
	"github.com/event-intel/event-intel/backend/internal/httpapi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/api/v1/insights/{insight_id}/chat", h.getOrCreate)
	r.Get("/api/v1/chats/{chat_id}/messages", h.listMessages)
	r.Post("/api/v1/chats/{chat_id}/messages", h.addMessage)
	// Потоковый дубликат addMessage: первый токен ответа приходит через ~1-3с
	// вместо полного ожидания генерации. Ошибки валидации/авторизации
	// возвращаются обычным JSON ДО старта SSE.
	r.Post("/api/v1/chats/{chat_id}/messages/stream", h.addMessageStream)
}

func (h *Handler) getOrCreate(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	insightID, err := uuid.Parse(chi.URLParam(r, "insight_id"))
	if !ok {
		writeUnauthorized(w)
		return
	}
	if err != nil {
		writeServiceError(w, ErrNotFound)
		return
	}
	thread, created, err := h.service.GetOrCreate(r.Context(), userID, insightID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, thread)
}

func (h *Handler) listMessages(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	threadID, err := uuid.Parse(chi.URLParam(r, "chat_id"))
	if !ok {
		writeUnauthorized(w)
		return
	}
	if err != nil {
		writeServiceError(w, ErrNotFound)
		return
	}
	limit := DefaultLimit
	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil {
			writeServiceError(w, ErrInvalidInput)
			return
		}
	}
	page, err := h.service.ListMessages(r.Context(), userID, threadID, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, page)
}

func (h *Handler) addMessage(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	threadID, err := uuid.Parse(chi.URLParam(r, "chat_id"))
	if !ok {
		writeUnauthorized(w)
		return
	}
	if err != nil {
		writeServiceError(w, ErrNotFound)
		return
	}
	var input struct {
		Content string `json:"content"`
	}
	if !httpapi.DecodeJSON(w, r, &input) {
		httpapi.WriteError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON")
		return
	}
	exchange, err := h.service.AddMessage(r.Context(), userID, threadID, input.Content)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusCreated, exchange)
}

func (h *Handler) addMessageStream(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	threadID, err := uuid.Parse(chi.URLParam(r, "chat_id"))
	if !ok {
		writeUnauthorized(w)
		return
	}
	if err != nil {
		writeServiceError(w, ErrNotFound)
		return
	}
	var input struct {
		Content string `json:"content"`
	}
	if !httpapi.DecodeJSON(w, r, &input) {
		httpapi.WriteError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON")
		return
	}
	events, err := h.service.AddMessageStream(r.Context(), userID, threadID, input.Content)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "Streaming is not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	// Прокси не должны буферизовать SSE-поток.
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	flush := func(event string, payload map[string]any) {
		data, marshalErr := json.Marshal(payload)
		if marshalErr != nil {
			return
		}
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
		flusher.Flush()
	}
	for ev := range events {
		switch {
		case ev.Err != nil:
			flush("error", map[string]any{"message": ev.Err.Error(), "partial": ev.Content != ""})
		case ev.Done:
			payload := map[string]any{"content": ev.Content}
			if ev.Exchange != nil {
				payload["user"] = ev.Exchange.User
				payload["assistant"] = ev.Exchange.Assistant
			}
			flush("done", payload)
		case ev.Delta != "":
			flush("delta", map[string]any{"text": ev.Delta})
		}
	}
}

func writeUnauthorized(w http.ResponseWriter) {
	httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
	case errors.Is(err, ErrInvalidInput):
		httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Request input is invalid")
	case errors.Is(err, ErrMessageLimitReached):
		httpapi.WriteError(w, http.StatusBadRequest, "limit_reached", "Достигнут лимит: не более 20 сообщений в одном чате")
	case errors.Is(err, ErrThreadBusy):
		httpapi.WriteError(w, http.StatusConflict, "chat_busy", "В этом чате уже обрабатывается сообщение")
	default:
		if !httpapi.WriteGRPCError(w, err) {
			httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
		}
	}
}
