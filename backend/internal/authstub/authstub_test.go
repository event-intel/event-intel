package authstub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/event-intel/event-intel/backend/internal/auth"
	"github.com/event-intel/event-intel/backend/internal/demodata"
	"golang.org/x/crypto/bcrypt"
)

func TestLoginReturnsJWTAndAssignedCompanies(t *testing.T) {
	db, err := OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)

	request := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{"email":"user1@test.com","password":"pass1"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	NewHandler(db, "http://main-service").Router().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", response.Code, response.Body.String())
	}

	var result loginResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Token == "" || len(result.Companies) != 2 {
		t.Fatalf("login response = %+v", result)
	}
	if result.Companies[0].ID != 1 || result.Companies[0].Name != "ИП Компания 1" || result.Companies[1].ID != 2 {
		t.Fatalf("companies = %+v", result.Companies)
	}
	claims, err := auth.ParseToken(result.Token)
	if err != nil {
		t.Fatalf("parse login token: %v", err)
	}
	fixture := demodata.Users()[0]
	if claims.UserID != fixture.ID || claims.Email != fixture.Email {
		t.Fatalf("token claims = %+v", claims)
	}

	var user User
	if err := db.First(&user, 1).Error; err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(user.PasswordHash, []byte("pass1")) || bcrypt.CompareHashAndPassword(user.PasswordHash, []byte("pass1")) != nil {
		t.Fatal("demo password is not stored as a bcrypt hash")
	}
}

func TestCompanyEndpointRequiresJWTAndBuildsMappedRedirect(t *testing.T) {
	db, err := OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	router := NewHandler(db, "http://main-service").Router()

	unauthorized := httptest.NewRecorder()
	router.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/companies/1", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", unauthorized.Code)
	}

	fixture := demodata.Users()[0]
	token, err := auth.CreateToken(fixture.ID, fixture.Email)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/companies/1", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("company status = %d, body = %s", response.Code, response.Body.String())
	}

	var result redirectResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	redirect, err := url.Parse(result.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	if result.ID != 1 || result.Name != "ИП Компания 1" || redirect.Query().Get("company_id") != fixture.Companies[0].SyntheticU || redirect.Query().Get("token") != token {
		t.Fatalf("redirect response = %+v", result)
	}

	foreign := httptest.NewRequest(http.MethodGet, "/companies/3", nil)
	foreign.Header.Set("Authorization", "Bearer "+token)
	foreignResponse := httptest.NewRecorder()
	router.ServeHTTP(foreignResponse, foreign)
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("unassigned company status = %d, want %d", foreignResponse.Code, http.StatusNotFound)
	}
}
