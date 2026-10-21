package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/event-intel/event-intel/backend/internal/httpapi"
	"github.com/go-chi/chi/v5"
)

const (
	sessionCookie = "session"
)

type contextKey struct{}

type Handler struct {
	service      *Service
	cookieSecure bool
}

func NewHandler(service *Service, cookieSecure bool) *Handler {
	return &Handler{service: service, cookieSecure: cookieSecure}
}

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "Resource not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	})
	r.Post("/api/v1/auth/register", h.register)
	r.Post("/api/v1/auth/login", h.login)
	r.Group(func(r chi.Router) {
		r.Use(h.Authenticate)
		r.Post("/api/v1/auth/logout", h.logout)
		r.Get("/api/v1/users/me", h.me)
	})
	return r
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !httpapi.DecodeJSON(w, r, &input) {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON")
		return
	}
	user, err := h.service.Register(r.Context(), input.Email, input.Password)
	switch {
	case errors.Is(err, ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "Email or password is invalid")
	case errors.Is(err, ErrEmailTaken):
		writeError(w, http.StatusConflict, "email_taken", "Email is already registered")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
	default:
		writeJSON(w, http.StatusCreated, user)
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !httpapi.DecodeJSON(w, r, &input) {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON")
		return
	}
	user, token, err := h.service.Login(r.Context(), input.Email, input.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: h.cookieSecure,
		SameSite: http.SameSiteLaxMode, Expires: time.Now().Add(sessionDuration), MaxAge: int(sessionDuration.Seconds()),
	})
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
			return
		}
		user, err := h.service.UserForToken(r.Context(), cookie.Value)
		if errors.Is(err, ErrUnauthorized) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
			return
		}
		ctx := context.WithValue(r.Context(), contextKey{}, authenticated{user: user, token: cookie.Value})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type authenticated struct {
	user  User
	token string
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFromContext(r.Context())
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	auth := r.Context().Value(contextKey{}).(authenticated)
	if err := h.service.Logout(r.Context(), auth.token); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "An internal error occurred")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, Secure: h.cookieSecure,
		SameSite: http.SameSiteLaxMode, Expires: time.Unix(1, 0), MaxAge: -1,
	})
	w.WriteHeader(http.StatusNoContent)
}

func UserFromContext(ctx context.Context) (User, bool) {
	authenticated, ok := ctx.Value(contextKey{}).(authenticated)
	return authenticated.user, ok
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	httpapi.WriteJSON(w, status, value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	httpapi.WriteError(w, status, code, message)
}
