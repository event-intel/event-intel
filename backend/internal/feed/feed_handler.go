package feed

import (
	"errors"
	"log"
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
	r.Get("/api/v1/companies/{company_id}/insights", h.list)
	r.Post("/api/v1/companies/{company_id}/insights/generate", h.generate)
	r.Get("/api/v1/insights/{insight_id}", h.get)
}

func (h *Handler) generate(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Bearer token required")
		return
	}
	companyID := chi.URLParam(r, "company_id")
	if companyID == "" {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	limit := DefaultLimit
	if value := r.URL.Query().Get("limit"); value != "" {
		if l, err := strconv.Atoi(value); err == nil && l > 0 {
			limit = l
		}
	}
	page, err := h.service.List(r.Context(), userID, companyID, r.URL.Query().Get("q"), "", limit)
	handleResult(w, page, err)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Bearer token required")
		return
	}
	companyID := chi.URLParam(r, "company_id")
	if companyID == "" {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	limit := DefaultLimit
	var err error
	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Pagination parameters are invalid")
			return
		}
	}
	var page Page
	if r.URL.Query().Get("cached") == "true" {
		page, err = h.service.ListCached(r.Context(), userID, companyID, r.URL.Query().Get("q"), r.URL.Query().Get("cursor"), limit)
	} else {
		page, err = h.service.List(r.Context(), userID, companyID, r.URL.Query().Get("q"), r.URL.Query().Get("cursor"), limit)
	}
	handleResult(w, page, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Bearer token required")
		return
	}
	insightID, err := uuid.Parse(chi.URLParam(r, "insight_id"))
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	insight, err := h.service.Get(r.Context(), userID, insightID)
	handleResult(w, insight, err)
}

func handleResult(w http.ResponseWriter, result any, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
	case errors.Is(err, ErrInvalidInput):
		httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Pagination parameters are invalid")
	case err != nil:
		log.Printf("feed handler error: %v", err)
		if !httpapi.WriteGRPCError(w, err) {
			httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
		}
	default:
		httpapi.WriteJSON(w, http.StatusOK, result)
	}
}
