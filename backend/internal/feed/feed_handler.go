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
	service *auth.Service
}

func NewHandler(service *auth.Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes — защищённые маршруты (навешиваются на группу с Authenticate).
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/api/v1/companies/{company_id}/insights", h.list)
	r.Get("/api/v1/insights/{insight_id}", h.get)
}

// RegisterModerationRoutes — маршруты модерации (навешиваются на группу
// с Authenticate + RequireRole(admin, service_lawyer)).
func (h *Handler) RegisterModerationRoutes(r chi.Router) {
	r.Post("/api/v1/insights/{insight_id}/hide", h.hide)
	r.Delete("/api/v1/insights/{insight_id}/hide", h.unhide)
	r.Get("/api/v1/feed/moderation/hidden", h.listHidden)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	companyID, err := uuid.Parse(chi.URLParam(r, "company_id"))
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	limit := auth.DefaultLimit
	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Pagination parameters are invalid")
			return
		}
	}
	page, err := h.service.List(r.Context(), user.ID, companyID, user.Roles, r.URL.Query().Get("cursor"), limit)
	handleResult(w, page, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	insightID, err := uuid.Parse(chi.URLParam(r, "insight_id"))
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	insight, err := h.service.Get(r.Context(), user.ID, insightID, user.Roles)
	handleResult(w, insight, err)
}

// hide помечает инсайт как скрытый. Тело: { "reason": "..." }.
func (h *Handler) hide(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	insightID, err := uuid.Parse(chi.URLParam(r, "insight_id"))
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if !httpapi.DecodeJSON(w, r, &input) {
		httpapi.WriteError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON")
		return
	}
	if err := h.service.Hide(r.Context(), insightID, user.ID, input.Reason); err != nil {
		switch {
		case errors.Is(err, auth.ErrAlreadyHidden):
			httpapi.WriteError(w, http.StatusConflict, "already_hidden", "Insight is already hidden")
		case errors.Is(err, auth.ErrNotFound):
			httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		case errors.Is(err, auth.ErrInvalidInput):
			httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Reason is required")
		default:
			httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unhide снимает скрытие.
func (h *Handler) unhide(w http.ResponseWriter, r *http.Request) {
	_, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	insightID, err := uuid.Parse(chi.URLParam(r, "insight_id"))
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	if err := h.service.Unhide(r.Context(), insightID); err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listHidden отдаёт страницу скрытых инсайтов.
func (h *Handler) listHidden(w http.ResponseWriter, r *http.Request) {
	_, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	limit := auth.DefaultLimit
	if value := r.URL.Query().Get("limit"); value != "" {
		v, err := strconv.Atoi(value)
		if err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Pagination parameters are invalid")
			return
		}
		limit = v
	}
	page, err := h.service.ListHidden(r.Context(), r.URL.Query().Get("cursor"), limit)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidInput):
			httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Pagination parameters are invalid")
		default:
			httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
		}
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, page)
}

func handleResult(w http.ResponseWriter, result any, err error) {
	switch {
	case errors.Is(err, auth.ErrNotFound):
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
	case errors.Is(err, auth.ErrInvalidInput):
		httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Pagination parameters are invalid")
	case err != nil:
		httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
	default:
		httpapi.WriteJSON(w, http.StatusOK, result)
	}
}
