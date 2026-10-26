package companies

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/event-intel/event-intel/backend/internal/auth"
	"github.com/event-intel/event-intel/backend/internal/httpapi"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
	access  AccessChecker
}

func NewHandler(service *Service, access AccessChecker) *Handler {
	return &Handler{service: service, access: access}
}

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/{id}", h.getCompanyProfile)
	r.Get("/{id}/related", h.getRelatedCompanies)
	return r
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/api/v1/companies/{id}", h.getCompanyProfile)
	r.Get("/api/v1/companies/{id}/related", h.getRelatedCompanies)
}

func (h *Handler) getCompanyProfile(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, `{"error":"missing company id"}`, http.StatusBadRequest)
		return
	}
	if !h.authorizeCompany(w, r, id) {
		return
	}

	comp, err := h.service.GetCompanyProfile(r.Context(), id)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(comp)
}

func (h *Handler) getRelatedCompanies(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, `{"error":"missing company id"}`, http.StatusBadRequest)
		return
	}
	if !h.authorizeCompany(w, r, id) {
		return
	}

	limit := 15
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	res, err := h.service.GetRelatedCompanies(r.Context(), id, limit)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (h *Handler) authorizeCompany(w http.ResponseWriter, r *http.Request, companyID string) bool {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Bearer token required")
		return false
	}
	allowed, err := h.access.HasAccess(r.Context(), userID, companyID)
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
		return false
	}
	if !allowed {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
		return false
	}
	return true
}
