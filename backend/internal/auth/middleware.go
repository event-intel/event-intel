package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/event-intel/event-intel/backend/internal/httpapi"
)

type contextKey struct{}

// Authenticate — middleware, который:
//  1. Читает Authorization: Bearer <access_token>.
//  2. Валидирует JWT через Keycloak JWKS.
//  3. По claims синхронизирует профиль и роли в локальную БД (upsert).
//  4. Кладёт User в request context (доступ через UserFromContext).
//
// Middleware отказывает с 401, если токена нет или он невалиден,
// и с 500, если синхронизация с БД упала (это инфраструктурная ошибка).
func (h *Handler) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := extractBearer(r)
		if err != nil {
			httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
			return
		}

		claims, err := h.verifier.Verify(r.Context(), raw)
		if err != nil {
			switch {
			case errors.Is(err, ErrExpiredToken):
				httpapi.WriteError(w, http.StatusUnauthorized, "token_expired", "Access token expired")
			case errors.Is(err, ErrMissingToken):
				httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
			default:
				httpapi.WriteError(w, http.StatusUnauthorized, "invalid_token", "Access token is invalid")
			}
			return
		}

		user, err := h.service.SyncUserFromClaims(r.Context(), claims)
		if err != nil {
			log.Printf("authentication profile sync failed: %v", err)
			httpapi.WriteError(w, http.StatusInternalServerError, "internal_error", "Failed to sync user profile")
			return
		}

		ctx := context.WithValue(r.Context(), contextKey{}, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// extractBearer достаёт токен из заголовка Authorization: Bearer <token>.
func extractBearer(r *http.Request) (string, error) {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		return "", ErrMissingToken
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		return "", ErrInvalidToken
	}
	token := strings.TrimSpace(strings.TrimPrefix(auth, prefix))
	if token == "" {
		return "", ErrInvalidToken
	}
	return token, nil
}

// RequireRole возвращает middleware, который пускает дальше только при наличии
// хотя бы одной из указанных ролей. Иначе 403 forbidden.
//
// Использование:
//
//	r.With(auth.RequireRole(auth.RoleAdmin)).Get("/api/v1/admin/users", ...)
//	r.With(auth.RequireRole(auth.RoleAdmin, auth.RoleServiceLawyer)).Post("/api/v1/feed/moderation/...", ...)
func (h *Handler) RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := UserFromContext(r.Context())
			if !ok {
				httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
				return
			}
			if !user.HasAnyRole(roles...) {
				httpapi.WriteError(w, http.StatusForbidden, "forbidden", "Insufficient permissions")
				return
			}
			next.ServeHTTP(w, r.WithContext(r.Context()))
		})
	}
}

// UserFromContext — типобезопасная извлекалка User из контекста.
// Возвращает (User, true) если middleware Authenticate отработал.
func UserFromContext(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(contextKey{}).(User)
	return user, ok
}

// HasAnyRole — метод на User для удобства в middleware (см. RequireRole).
// HasRole(r) для одной роли — в roles.go.
func (u User) HasAnyRole(roles ...string) bool {
	for _, want := range roles {
		for _, have := range u.Roles {
			if have == want {
				return true
			}
		}
	}
	return false
}
