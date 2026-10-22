package auth

import (
	"net/http"

	"github.com/event-intel/event-intel/backend/internal/config"
	"github.com/event-intel/event-intel/backend/internal/httpapi"
	"github.com/go-chi/chi/v5"
)

// Handler хранит verifier OIDC, сервис синхронизации и конфиг.
type Handler struct {
	service  *Service
	verifier *Verifier
	cfg      config.Config
}

func NewHandler(service *Service, verifier *Verifier, cfg config.Config) *Handler {
	return &Handler{service: service, verifier: verifier, cfg: cfg}
}

// Routes регистрирует только публичные endpoint-ы.
//
// Защищённые endpoint-ы (/users/me, feed, chat, moderation) регистрируются
// вне этого метода, в cmd/server/main.go, на группе маршрутов с middleware
// Authenticate.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpapi.WriteError(w, http.StatusNotFound, "not_found", "Resource not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		httpapi.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	})

	// Публичная конфигурация OIDC: фронтенд использует, чтобы узнать, куда
	// редиректить на логин. Не раскрывает никаких секретов.
	r.Get("/api/v1/auth/oidc", h.oidcConfig)

	// /api/v1/users/me — защищён, регистрируется в main.go на группе с
	// Authenticate. Реализация — h.me.
	return r
}

// oidcConfig отдаёт публичные параметры Keycloak realm-а.
//
// Фронтенд использует их для инициализации keycloak-js или другого OIDC-клиента.
type oidcConfigResponse struct {
	Issuer        string `json:"issuer"`
	Authorization string `json:"authorization_endpoint"`
	Token         string `json:"token_endpoint"`
	Jwks          string `json:"jwks_uri"`
	UserInfo      string `json:"userinfo_endpoint"`
	Logout        string `json:"end_session_endpoint"`
	ClientID      string `json:"client_id"`
	Realm         string `json:"realm"`
	ExternalURL   string `json:"external_url"`
}

func (h *Handler) oidcConfig(w http.ResponseWriter, _ *http.Request) {
	issuer := h.cfg.KeycloakExternalURL + "/realms/" + h.cfg.KeycloakRealm
	httpapi.WriteJSON(w, http.StatusOK, oidcConfigResponse{
		Issuer:        issuer,
		Authorization: issuer + "/protocol/openid-connect/auth",
		Token:         issuer + "/protocol/openid-connect/token",
		Jwks:          issuer + "/protocol/openid-connect/certs",
		UserInfo:      issuer + "/protocol/openid-connect/userinfo",
		Logout:        issuer + "/protocol/openid-connect/logout",
		ClientID:      h.cfg.KeycloakClientID,
		Realm:         h.cfg.KeycloakRealm,
		ExternalURL:   h.cfg.KeycloakExternalURL,
	})
}

// Me возвращает текущего пользователя вместе с ролями.
// Должен быть зарегистрирован под middleware Authenticate.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, user)
}
