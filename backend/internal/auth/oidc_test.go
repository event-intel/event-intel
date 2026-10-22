package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testIssuer   = "https://login.example.test/realms/event-intel"
	testAudience = "event-intel-api"
)

type testJWKS struct {
	mu       sync.Mutex
	keys     []byte
	requests int
}

func (j *testJWKS) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.requests++
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(j.keys)
}

func (j *testJWKS) setKeys(keys []byte) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.keys = keys
}

func (j *testJWKS) requestCount() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.requests
}

func newTestVerifier(t *testing.T, privateKey *rsa.PrivateKey, kid string) (*Verifier, *testJWKS) {
	t.Helper()
	jwks := &testJWKS{keys: marshalTestJWKS(t, privateKey, kid)}
	server := httptest.NewServer(jwks)
	t.Cleanup(server.Close)

	verifier := NewVerifier("http://keycloak.internal:8080", "https://login.example.test", "event-intel", testAudience)
	verifier.jwksURL = server.URL
	verifier.http = server.Client()
	return verifier, jwks
}

func marshalTestJWKS(t *testing.T, privateKey *rsa.PrivateKey, kid string) []byte {
	t.Helper()
	publicKey := privateKey.PublicKey
	key := map[string]string{
		"kid": kid,
		"kty": "RSA",
		"n":   base64.RawURLEncoding.EncodeToString(publicKey.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(publicKey.E)).Bytes()),
	}
	data, err := json.Marshal(map[string]any{"keys": []any{key}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func makeSignedTestToken(t *testing.T, key *rsa.PrivateKey, kid string, claims jwt.Claims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func validTestClaims() Claims {
	return Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    testIssuer,
			Subject:   "11111111-1111-1111-1111-111111111111",
			Audience:  jwt.ClaimStrings{testAudience},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
		RealmAccess: RealmAccess{Roles: []string{RoleUser}},
	}
}

func TestVerifyAcceptsValidKeycloakToken(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := newTestVerifier(t, privateKey, "key-1")
	token := makeSignedTestToken(t, privateKey, "key-1", validTestClaims())

	claims, err := verifier.Verify(context.Background(), token)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if claims.Subject != "11111111-1111-1111-1111-111111111111" || claims.RealmAccess.Roles[0] != RoleUser {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestVerifyRejectsMissingToken(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := newTestVerifier(t, privateKey, "key-1")
	if _, err := verifier.Verify(context.Background(), ""); err != ErrMissingToken {
		t.Fatalf("Verify() error = %v, want %v", err, ErrMissingToken)
	}
}

func TestVerifyRejectsInvalidSignature(t *testing.T) {
	trustedKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	untrustedKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := newTestVerifier(t, trustedKey, "key-1")
	token := makeSignedTestToken(t, untrustedKey, "key-1", validTestClaims())

	if _, err := verifier.Verify(context.Background(), token); err == nil || !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("Verify() error = %v, want ErrInvalidToken", err)
	}
}

func TestVerifyRejectsInvalidClaims(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := newTestVerifier(t, privateKey, "key-1")

	tests := []struct {
		name      string
		claims    Claims
		wantError error
	}{
		{
			name: "wrong issuer",
			claims: func() Claims {
				claims := validTestClaims()
				claims.Issuer = "https://other.example.test/realms/event-intel"
				return claims
			}(),
			wantError: ErrWrongIssuer,
		},
		{
			name: "wrong audience",
			claims: func() Claims {
				claims := validTestClaims()
				claims.Audience = jwt.ClaimStrings{"another-client"}
				return claims
			}(),
			wantError: ErrWrongAudience,
		},
		{
			name: "missing subject",
			claims: func() Claims {
				claims := validTestClaims()
				claims.Subject = ""
				return claims
			}(),
			wantError: ErrUnknownSubject,
		},
		{
			name: "missing roles",
			claims: func() Claims {
				claims := validTestClaims()
				claims.RealmAccess.Roles = nil
				return claims
			}(),
			wantError: ErrNoRoles,
		},
		{
			name: "expired",
			claims: func() Claims {
				claims := validTestClaims()
				claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
				return claims
			}(),
			wantError: ErrExpiredToken,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			token := makeSignedTestToken(t, privateKey, "key-1", test.claims)
			if _, err := verifier.Verify(context.Background(), token); err != test.wantError {
				t.Fatalf("Verify() error = %v, want %v", err, test.wantError)
			}
		})
	}
}

func TestVerifyRequiresAudienceInsteadOfAuthorizedParty(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier, _ := newTestVerifier(t, privateKey, "key-1")
	claims := jwt.MapClaims{
		"iss":          testIssuer,
		"sub":          "11111111-1111-1111-1111-111111111111",
		"azp":          testAudience,
		"exp":          time.Now().Add(time.Hour).Unix(),
		"realm_access": map[string]any{"roles": []string{RoleUser}},
	}
	token := makeSignedTestToken(t, privateKey, "key-1", claims)

	if _, err := verifier.Verify(context.Background(), token); err != ErrWrongAudience {
		t.Fatalf("Verify() error = %v, want %v", err, ErrWrongAudience)
	}
}

func TestVerifyRefreshesJWKSForUnknownKeyID(t *testing.T) {
	firstKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	secondKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier, jwks := newTestVerifier(t, firstKey, "key-1")
	firstToken := makeSignedTestToken(t, firstKey, "key-1", validTestClaims())
	if _, err := verifier.Verify(context.Background(), firstToken); err != nil {
		t.Fatalf("Verify() with initial key error = %v", err)
	}

	jwks.setKeys(marshalTestJWKS(t, secondKey, "key-2"))
	secondToken := makeSignedTestToken(t, secondKey, "key-2", validTestClaims())
	if _, err := verifier.Verify(context.Background(), secondToken); err != nil {
		t.Fatalf("Verify() with rotated key error = %v", err)
	}
	if got := jwks.requestCount(); got != 2 {
		t.Fatalf("JWKS requests = %d, want 2", got)
	}
}

func TestNewVerifierUsesExternalIssuerAndInternalJWKS(t *testing.T) {
	verifier := NewVerifier("http://keycloak:8080/", "https://auth.example.test/", "realm", "client")
	if verifier.issuer != "https://auth.example.test/realms/realm" {
		t.Fatalf("issuer = %q", verifier.issuer)
	}
	if verifier.jwksURL != "http://keycloak:8080/realms/realm/protocol/openid-connect/certs" {
		t.Fatalf("JWKS URL = %q", verifier.jwksURL)
	}
	if verifier.http == nil || verifier.http.Timeout != 5*time.Second {
		t.Fatalf("unexpected HTTP client: %+v", verifier.http)
	}
}
