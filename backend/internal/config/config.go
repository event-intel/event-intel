package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL     string
	HTTPAddr        string
	CookieSecure    bool
	AnswerGenerator string

	// Keycloak OIDC
	KeycloakURL         string // внутренний URL (как бэк видит Keycloak, например http://keycloak:8080)
	KeycloakExternalURL string // внешний URL (как фронт/curl видит Keycloak, например http://localhost:8081)
	KeycloakRealm       string
	KeycloakClientID    string // ожидаемая аудитория в access token
}

func Load() (Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	secure := os.Getenv("COOKIE_SECURE")
	production := os.Getenv("APP_ENV") == "production"
	cookieSecure := production
	if secure != "" {
		var err error
		cookieSecure, err = strconv.ParseBool(secure)
		if err != nil {
			return Config{}, fmt.Errorf("COOKIE_SECURE must be true or false: %w", err)
		}
		if production && !cookieSecure {
			return Config{}, fmt.Errorf("COOKIE_SECURE cannot be false in production")
		}
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	answerGenerator := os.Getenv("ANSWER_GENERATOR")
	if answerGenerator == "" {
		answerGenerator = "stub"
	}
	if answerGenerator != "stub" {
		return Config{}, fmt.Errorf("ANSWER_GENERATOR must be stub")
	}

	keycloakURL := os.Getenv("KEYCLOAK_URL")
	if keycloakURL == "" {
		return Config{}, fmt.Errorf("KEYCLOAK_URL is required (e.g. http://keycloak:8080)")
	}
	keycloakRealm := os.Getenv("KEYCLOAK_REALM")
	if keycloakRealm == "" {
		return Config{}, fmt.Errorf("KEYCLOAK_REALM is required (e.g. event-intel)")
	}
	keycloakClientID := os.Getenv("KEYCLOAK_CLIENT_ID")
	if keycloakClientID == "" {
		keycloakClientID = "event-intel-api"
	}
	keycloakExternalURL := os.Getenv("KEYCLOAK_EXTERNAL_URL")
	if keycloakExternalURL == "" {
		keycloakExternalURL = keycloakURL
	}

	if err := validateURL(keycloakURL, "KEYCLOAK_URL"); err != nil {
		return Config{}, err
	}
	if strings.TrimSpace(keycloakRealm) == "" {
		return Config{}, fmt.Errorf("KEYCLOAK_REALM cannot be empty")
	}

	return Config{
		DatabaseURL:         databaseURL,
		HTTPAddr:            addr,
		CookieSecure:        cookieSecure,
		AnswerGenerator:     answerGenerator,
		KeycloakURL:         strings.TrimRight(keycloakURL, "/"),
		KeycloakExternalURL: strings.TrimRight(keycloakExternalURL, "/"),
		KeycloakRealm:       keycloakRealm,
		KeycloakClientID:    keycloakClientID,
	}, nil
}

func validateURL(raw, envName string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s is not a valid URL: %w", envName, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%s must use http or https scheme", envName)
	}
	if u.Host == "" {
		return fmt.Errorf("%s must have a host", envName)
	}
	return nil
}
