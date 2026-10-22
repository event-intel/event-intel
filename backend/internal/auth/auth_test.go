package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type testAuthRepository struct {
	user       User
	upsertErr  error
	upsertID   uuid.UUID
	upsertMail string
	upsertRole []string
	calls      int
}

func (r *testAuthRepository) UpsertUserFromKeycloak(_ context.Context, id uuid.UUID, email string, roles []string) (User, error) {
	r.calls++
	r.upsertID = id
	r.upsertMail = email
	r.upsertRole = append([]string(nil), roles...)
	if r.upsertErr != nil {
		return User{}, r.upsertErr
	}
	user := User{ID: id, Email: email, Roles: append([]string(nil), roles...)}
	r.user = user
	return user, nil
}

func (r *testAuthRepository) ListUserRoles(context.Context, uuid.UUID) ([]string, error) {
	return append([]string(nil), r.user.Roles...), nil
}

func TestSyncUserFromClaimsFiltersUnknownRoles(t *testing.T) {
	userID := uuid.New()
	repo := &testAuthRepository{}
	service := NewService(repo)
	claims := Claims{
		RegisteredClaims: jwtRegisteredClaims(userID.String()),
		Email:            "user@example.test",
		RealmAccess: RealmAccess{Roles: []string{
			RoleAdmin, "offline_access", "default-roles-event-intel", RoleUser,
		}},
	}

	user, err := service.SyncUserFromClaims(context.Background(), claims)
	if err != nil {
		t.Fatalf("SyncUserFromClaims() error = %v", err)
	}
	if user.ID != userID || user.Email != claims.Email {
		t.Fatalf("user = %+v", user)
	}
	wantRoles := []string{RoleAdmin, RoleUser}
	if !equalRoles(repo.upsertRole, wantRoles) || !equalRoles(user.Roles, wantRoles) {
		t.Fatalf("synced roles = %v, user roles = %v, want %v", repo.upsertRole, user.Roles, wantRoles)
	}
}

func TestSyncUserFromClaimsDefaultsToUserRole(t *testing.T) {
	repo := &testAuthRepository{}
	service := NewService(repo)
	claims := Claims{RegisteredClaims: jwtRegisteredClaims(uuid.New().String())}

	user, err := service.SyncUserFromClaims(context.Background(), claims)
	if err != nil {
		t.Fatalf("SyncUserFromClaims() error = %v", err)
	}
	if !equalRoles(user.Roles, []string{RoleUser}) {
		t.Fatalf("roles = %v, want [%s]", user.Roles, RoleUser)
	}
}

func TestSyncUserFromClaimsRejectsInvalidSubject(t *testing.T) {
	repo := &testAuthRepository{}
	service := NewService(repo)
	_, err := service.SyncUserFromClaims(context.Background(), Claims{
		RegisteredClaims: jwtRegisteredClaims("not-a-uuid"),
	})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("SyncUserFromClaims() error = %v, want ErrUnauthorized", err)
	}
	if repo.calls != 0 {
		t.Fatalf("repository calls = %d, want 0", repo.calls)
	}
}

func TestSyncUserFromClaimsWrapsRepositoryError(t *testing.T) {
	wantErr := errors.New("database unavailable")
	repo := &testAuthRepository{upsertErr: wantErr}
	service := NewService(repo)
	_, err := service.SyncUserFromClaims(context.Background(), Claims{
		RegisteredClaims: jwtRegisteredClaims(uuid.New().String()),
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("SyncUserFromClaims() error = %v, want wrapped repository error", err)
	}
}

func TestAuthenticateAddsUserToRequestContext(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := newTestVerifier(t, privateKey, "key-1")
	userID := uuid.New()
	claims := validTestClaims()
	claims.Subject = userID.String()
	claims.Email = "user@example.test"
	claims.RealmAccess.Roles = []string{RoleServiceLawyer}
	token := makeSignedTestToken(t, privateKey, "key-1", claims)
	repo := &testAuthRepository{}
	handler := &Handler{service: NewService(repo), verifier: verifier}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFromContext(r.Context())
		if !ok || user.ID != userID || !equalRoles(user.Roles, []string{RoleServiceLawyer}) {
			http.Error(w, "unexpected user in context", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	handler.Authenticate(next).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if repo.calls != 1 {
		t.Fatalf("repository calls = %d, want 1", repo.calls)
	}
}

func TestAuthenticateRejectsMissingBearerToken(t *testing.T) {
	handler := &Handler{}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	recorder := httptest.NewRecorder()
	handler.Authenticate(next).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(recorder.Body.String(), "unauthorized") {
		t.Fatalf("body = %q, want unauthorized error", recorder.Body.String())
	}
}

func TestRequireRoleRejectsUserWithoutRequiredRole(t *testing.T) {
	handler := &Handler{}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodPost, "/admin", nil)
	request = request.WithContext(context.WithValue(request.Context(), contextKey{}, User{Roles: []string{RoleUser}}))
	recorder := httptest.NewRecorder()
	handler.RequireRole(RoleAdmin)(next).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func jwtRegisteredClaims(subject string) jwt.RegisteredClaims {
	return jwt.RegisteredClaims{Subject: subject}
}

func equalRoles(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
