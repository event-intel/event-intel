package companies

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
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
