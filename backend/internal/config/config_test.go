package config

import (
	"strings"
	"testing"
)

func setRequiredEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost/event_intel")
	t.Setenv("KEYCLOAK_URL", "http://keycloak:8080/")
	t.Setenv("KEYCLOAK_EXTERNAL_URL", "https://login.example.test/")
	t.Setenv("KEYCLOAK_REALM", "event-intel")
	t.Setenv("KEYCLOAK_CLIENT_ID", "")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("ANSWER_GENERATOR", "")
}

func TestLoadKeycloakConfiguration(t *testing.T) {
	setRequiredEnvironment(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.KeycloakURL != "http://keycloak:8080" || cfg.KeycloakExternalURL != "https://login.example.test" {
		t.Fatalf("Keycloak URLs = %q and %q", cfg.KeycloakURL, cfg.KeycloakExternalURL)
	}
	if cfg.KeycloakRealm != "event-intel" || cfg.KeycloakClientID != "event-intel-api" {
		t.Fatalf("Keycloak realm/client = %q/%q", cfg.KeycloakRealm, cfg.KeycloakClientID)
	}
}

func TestLoadRejectsInvalidExternalKeycloakURL(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("KEYCLOAK_EXTERNAL_URL", "ftp://login.example.test")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "KEYCLOAK_EXTERNAL_URL") {
		t.Fatalf("Load() error = %v, want invalid external URL", err)
	}
}

func TestLoadRequiresKeycloakURL(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("KEYCLOAK_URL", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "KEYCLOAK_URL") {
		t.Fatalf("Load() error = %v, want missing Keycloak URL", err)
	}
}
