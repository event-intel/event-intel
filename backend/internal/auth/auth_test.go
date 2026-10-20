package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type memoryRepository struct {
	users    map[string]userRecord
	sessions map[[32]byte]time.Time
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{users: make(map[string]userRecord), sessions: make(map[[32]byte]time.Time)}
}

func (r *memoryRepository) CreateUser(_ context.Context, id uuid.UUID, email, passwordHash string) (User, error) {
	if _, exists := r.users[email]; exists {
		return User{}, ErrEmailTaken
	}
	user := User{ID: id, Email: email, CreatedAt: time.Now()}
	r.users[email] = userRecord{User: user, PasswordHash: passwordHash}
	return user, nil
}

func (r *memoryRepository) FindUserByEmail(_ context.Context, email string) (userRecord, error) {
	user, exists := r.users[email]
	if !exists {
		return userRecord{}, ErrUnauthorized
	}
	return user, nil
}

func (r *memoryRepository) CreateSession(_ context.Context, _ uuid.UUID, hash [32]byte, expires time.Time) error {
	r.sessions[hash] = expires
	return nil
}

func (r *memoryRepository) FindUserByTokenHash(_ context.Context, hash [32]byte, now time.Time) (User, error) {
	expires, exists := r.sessions[hash]
	if !exists || !expires.After(now) {
		return User{}, ErrUnauthorized
	}
	for _, user := range r.users {
		return user.User, nil
	}
	return User{}, ErrUnauthorized
}

func (r *memoryRepository) DeleteSession(_ context.Context, hash [32]byte) error {
	delete(r.sessions, hash)
	return nil
}

func TestAuthHTTPFlow(t *testing.T) {
	repo := newMemoryRepository()
	service, err := NewService(repo)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(service, false).Routes()

	register := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register",
		strings.NewReader(`{"email":" USER@Example.com ","password":"a password with spaces"}`))
	register.Header.Set("Content-Type", "application/json")
	registered := httptest.NewRecorder()
	handler.ServeHTTP(registered, register)
	if registered.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", registered.Code, registered.Body)
	}
	if strings.Contains(registered.Body.String(), "password") || strings.Contains(registered.Body.String(), "argon2") {
		t.Fatalf("registration leaked password data: %s", registered.Body)
	}

	login := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"email":"user@example.com","password":"a password with spaces"}`))
	login.Header.Set("Content-Type", "application/json")
	loggedIn := httptest.NewRecorder()
	handler.ServeHTTP(loggedIn, login)
	cookies := loggedIn.Result().Cookies()
	if loggedIn.Code != http.StatusOK || len(cookies) != 1 {
		t.Fatalf("login status = %d, cookies = %d, body = %s", loggedIn.Code, len(cookies), loggedIn.Body)
	}
	cookie := cookies[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Secure {
		t.Fatalf("unexpected session cookie: %+v", cookie)
	}
	if _, exists := repo.sessions[sha256.Sum256([]byte(cookie.Value))]; !exists {
		t.Fatal("session token hash was not stored")
	}

	me := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	me.AddCookie(cookie)
	meResponse := httptest.NewRecorder()
	handler.ServeHTTP(meResponse, me)
	var user User
	if meResponse.Code != http.StatusOK || json.Unmarshal(meResponse.Body.Bytes(), &user) != nil ||
		user.Email != "user@example.com" {
		t.Fatalf("unexpected current-user response: %d %s", meResponse.Code, meResponse.Body)
	}

	logout := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logout.AddCookie(cookie)
	loggedOut := httptest.NewRecorder()
	handler.ServeHTTP(loggedOut, logout)
	if loggedOut.Code != http.StatusNoContent || len(repo.sessions) != 0 {
		t.Fatalf("logout status = %d, sessions = %d", loggedOut.Code, len(repo.sessions))
	}
}

func TestPasswordHash(t *testing.T) {
	password := " spaces and Case 123 "
	encoded, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if encoded == password || !verifyPassword(encoded, password) {
		t.Fatal("password hash did not verify")
	}
	if verifyPassword(encoded, password+"x") {
		t.Fatal("different password unexpectedly verified")
	}
}

func TestUnknownUserUsesInvalidCredentials(t *testing.T) {
	service, err := NewService(newMemoryRepository())
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = service.Login(context.Background(), "user@example.com", "valid length password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("login error = %v, want invalid credentials", err)
	}
}

func TestInputValidation(t *testing.T) {
	tests := []struct {
		email, password string
		valid           bool
	}{
		{"user@example.com", "long enough password", true},
		{" User@Example.com ", "long enough password", true},
		{"display name <user@example.com>", "long enough password", false},
		{"user@example.com", "short", false},
		{"user@example.com", "123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789", false},
	}
	for _, tt := range tests {
		if got := validEmail(normalizeEmail(tt.email)) && validPassword(tt.password); got != tt.valid {
			t.Errorf("valid input for %q = %v, want %v", tt.email, got, tt.valid)
		}
	}
}
