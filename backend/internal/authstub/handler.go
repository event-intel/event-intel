package authstub

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/event-intel/event-intel/backend/internal/auth"
	"github.com/event-intel/event-intel/backend/internal/httpapi"
	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type Handler struct {
	db             *gorm.DB
	mainServiceURL string
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type companyResponse struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type loginResponse struct {
	Token     string            `json:"token"`
	Companies []companyResponse `json:"companies"`
}

type redirectResponse struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	RedirectURL string `json:"redirect_url"`
}

func NewHandler(db *gorm.DB, mainServiceURL string) *Handler {
	return &Handler{db: db, mainServiceURL: strings.TrimRight(mainServiceURL, "/")}
}

func (h *Handler) Router() chi.Router {
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
			w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-CSRF-Token")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusOK)
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	router.Post("/login", h.login)
	router.With(auth.Middleware).Get("/companies/{id}", h.company)
	return router
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var input loginRequest
	if !httpapi.DecodeJSON(w, r, &input) {
		httpapi.WriteError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON")
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	if input.Email == "" || input.Password == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "invalid_input", "Email and password are required")
		return
	}

	var user User
	err := h.db.Preload("Companies").Where("email = ?", input.Email).First(&user).Error
	if err != nil || bcrypt.CompareHashAndPassword(user.PasswordHash, []byte(input.Password)) != nil {
		httpapi.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect")
		return
	}
	token, err := auth.CreateToken(user.MainServiceUserID, user.Email)
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "Could not create token")
		return
	}
	companies := make([]companyResponse, 0, len(user.Companies))
	for _, company := range user.Companies {
		companies = append(companies, companyResponse{ID: company.ID, Name: company.Name})
	}
	httpapi.WriteJSON(w, http.StatusOK, loginResponse{Token: token, Companies: companies})
}

func (h *Handler) company(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Bearer token required")
		return
	}
	companyID, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	if err != nil || companyID == 0 {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Company not found")
		return
	}

	var company Company
	err = h.db.Joins("JOIN auth_stub_user_companies AS membership ON membership.company_id = auth_stub_companies.id").
		Joins("JOIN auth_stub_users AS stub_user ON stub_user.id = membership.user_id").
		Where("auth_stub_companies.id = ? AND stub_user.main_service_user_id = ?", companyID, claims.UserID).
		First(&company).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || err != nil {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Company not found")
		return
	}
	redirectURL, err := h.redirectURL(company.SyntheticU, r.Header.Get("Authorization"))
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "Could not build redirect URL")
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, redirectResponse{ID: company.ID, Name: company.Name, RedirectURL: redirectURL})
}

func (h *Handler) redirectURL(companyID string, authorization string) (string, error) {
	target, err := url.Parse(h.mainServiceURL)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return "", fmt.Errorf("invalid main service URL")
	}
	query := target.Query()
	query.Set("company_id", companyID)
	query.Set("token", strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer ")))
	target.RawQuery = query.Encode()
	return target.String(), nil
}
