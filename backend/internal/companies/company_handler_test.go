package companies

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/event-intel/event-intel/backend/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type handlerTestRepository struct {
	profileCalls int
	relatedCalls int
}

func (r *handlerTestRepository) GetByID(_ context.Context, id string) (*Company, error) {
	r.profileCalls++
	return &Company{SyntheticU: id}, nil
}

func (r *handlerTestRepository) GetRelatedCompanies(_ context.Context, id string, _ int) (*RelatedCompaniesResult, error) {
	r.relatedCalls++
	return &RelatedCompaniesResult{PrimaryCompanyID: id}, nil
}

func (r *handlerTestRepository) UpsertCompany(_ context.Context, _ *Company) error {
	return nil
}

type handlerTestAccess struct {
	allowed   bool
	companyID string
	userID    uuid.UUID
}

func (a *handlerTestAccess) HasAccess(_ context.Context, userID uuid.UUID, companyID string) (bool, error) {
	a.userID, a.companyID = userID, companyID
	return a.allowed, nil
}

func TestCompanyRoutesRequireAuthentication(t *testing.T) {
	handler := NewHandler(NewService(&handlerTestRepository{}), &handlerTestAccess{allowed: true})
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/companies/U_67", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestCompanyRoutesHideCompaniesWithoutMembership(t *testing.T) {
	repo := &handlerTestRepository{}
	access := &handlerTestAccess{}
	router := authenticatedCompanyRouter(t, NewHandler(NewService(repo), access))

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/companies/U_67/related", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
	if access.companyID != "U_67" || access.userID == uuid.Nil {
		t.Fatalf("access check received user=%s company=%q", access.userID, access.companyID)
	}
	if repo.relatedCalls != 0 {
		t.Fatalf("repository was called %d times without access", repo.relatedCalls)
	}
}

func TestCompanyRoutesAllowMembership(t *testing.T) {
	repo := &handlerTestRepository{}
	router := authenticatedCompanyRouter(t, NewHandler(NewService(repo), &handlerTestAccess{allowed: true}))

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/companies/U_67", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if repo.profileCalls != 1 {
		t.Fatalf("repository calls = %d, want 1", repo.profileCalls)
	}
}

func authenticatedCompanyRouter(t *testing.T, handler *Handler) http.Handler {
	t.Helper()
	token, err := auth.CreateToken(uuid.New(), "user@example.com")
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Use(auth.Middleware)
	handler.RegisterRoutes(router)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		router.ServeHTTP(w, r)
	})
}
