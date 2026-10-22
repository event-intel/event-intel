package auth

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryUpsertUserFromKeycloak(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	adminPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	schema := "auth_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := adminPool.Exec(ctx, fmt.Sprintf(`CREATE SCHEMA "%s"`, schema)); err != nil {
		adminPool.Close()
		t.Fatalf("create isolated schema: %v", err)
	}

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		_, _ = adminPool.Exec(ctx, fmt.Sprintf(`DROP SCHEMA "%s" CASCADE`, schema))
		adminPool.Close()
		t.Fatalf("connect to isolated schema: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = adminPool.Exec(cleanupCtx, fmt.Sprintf(`DROP SCHEMA "%s" CASCADE`, schema))
		adminPool.Close()
	})

	_, err = pool.Exec(ctx, `
		CREATE TABLE users (
			id UUID PRIMARY KEY,
			email TEXT NOT NULL,
			keycloak_sub TEXT NOT NULL UNIQUE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE user_roles (
			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			role TEXT NOT NULL CHECK (role IN ('admin', 'service_lawyer', 'user')),
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			PRIMARY KEY (user_id, role)
		);`)
	if err != nil {
		t.Fatalf("create test tables: %v", err)
	}

	repository := NewPostgresRepository(pool)
	userID := uuid.New()
	user, err := repository.UpsertUserFromKeycloak(ctx, userID, "first@example.test", []string{RoleUser, RoleAdmin})
	if err != nil {
		t.Fatalf("initial upsert: %v", err)
	}
	if user.ID != userID || user.Email != "first@example.test" {
		t.Fatalf("initial user = %+v", user)
	}

	user, err = repository.UpsertUserFromKeycloak(ctx, userID, "updated@example.test", []string{RoleServiceLawyer})
	if err != nil {
		t.Fatalf("upsert existing user: %v", err)
	}
	if user.Email != "updated@example.test" {
		t.Fatalf("updated email = %q", user.Email)
	}

	roles, err := repository.ListUserRoles(ctx, userID)
	if err != nil {
		t.Fatalf("list roles: %v", err)
	}
	if !equalRoles(roles, []string{RoleServiceLawyer}) {
		t.Fatalf("stored roles = %v, want [%s]", roles, RoleServiceLawyer)
	}
}
