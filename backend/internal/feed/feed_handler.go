package feed

import (
	"errors"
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
	r.Get("/api/v1/insights/{insight_id}", h.get)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	companyID, err := uuid.Parse(chi.URLParam(r, "company_id"))
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	limit := DefaultLimit
	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Pagination parameters are invalid")
			return
		}
	}
	page, err := h.service.List(r.Context(), user.ID, companyID, r.URL.Query().Get("cursor"), limit)
	handleResult(w, page, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	insightID, err := uuid.Parse(chi.URLParam(r, "insight_id"))
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	insight, err := h.service.Get(r.Context(), user.ID, insightID)
	handleResult(w, insight, err)
}

func handleResult(w http.ResponseWriter, result any, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
	case errors.Is(err, ErrInvalidInput):
		httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Pagination parameters are invalid")
	case err != nil:
		httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
	default:
		httpapi.WriteJSON(w, http.StatusOK, result)
	}
}
