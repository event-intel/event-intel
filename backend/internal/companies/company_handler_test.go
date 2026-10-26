package companies

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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

func (r *handlerTestRepository) CreateCompany(_ context.Context, _ uuid.UUID, _ *Company) error {
	return nil
}

func (r *handlerTestRepository) ListUserCompanies(_ context.Context, _ uuid.UUID) ([]UserCompanyRecord, error) {
	return []UserCompanyRecord{}, nil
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

func TestCompanyCreateAndList(t *testing.T) {
	repo := &handlerTestRepository{}
	router := authenticatedCompanyRouter(t, NewHandler(NewService(repo), &handlerTestAccess{allowed: true}))

	// Test create company
	body := `{"type":"ООО","name":"Новая Компания","industries":["IT","софт"],"city":"Новосибирск"}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/companies", strings.NewReader(body))
	createReq.Header.Set("Content-Type", "application/json")
	createResp := httptest.NewRecorder()
	router.ServeHTTP(createResp, createReq)
	if createResp.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d, body: %s", createResp.Code, http.StatusCreated, createResp.Body.String())
	}

	// Test list companies
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/companies", nil)
	listResp := httptest.NewRecorder()
	router.ServeHTTP(listResp, listReq)
	if listResp.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d", listResp.Code, http.StatusOK)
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
