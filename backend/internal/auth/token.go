package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/event-intel/event-intel/backend/internal/httpapi"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const JWTSecret = "alpha-business-auth-stub-secret-for-local-testing"

type Claims struct {
	UserID uuid.UUID `json:"user_id"`
	Email  string    `json:"email"`
	jwt.RegisteredClaims
}

type contextKey struct{}

var ErrInvalidToken = errors.New("invalid token")

func CreateToken(userID uuid.UUID, email string) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID: userID,
		Email:  email,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "alpha-business-auth-stub",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(JWTSecret))
}

func ParseToken(raw string) (Claims, error) {
	claims := Claims{}
	token, err := jwt.ParseWithClaims(raw, &claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method %s", token.Method.Alg())
		}
		return []byte(JWTSecret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer("alpha-business-auth-stub"))
	if err != nil || !token.Valid || claims.UserID == uuid.Nil || claims.Email == "" {
		return Claims{}, ErrInvalidToken
	}
	return claims, nil
}

func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	claims, ok := ctx.Value(contextKey{}).(Claims)
	return claims.UserID, ok
}

func ClaimsFromContext(ctx context.Context) (Claims, bool) {
	claims, ok := ctx.Value(contextKey{}).(Claims)
	return claims, ok
}

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const prefix = "Bearer "
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, prefix) {
			httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Bearer token required")
			return
		}
		claims, err := ParseToken(strings.TrimSpace(strings.TrimPrefix(header, prefix)))
		if err != nil {
			httpapi.WriteError(w, http.StatusUnauthorized, "invalid_token", "Token is invalid or expired")
			return
		}
		ctx := context.WithValue(r.Context(), contextKey{}, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
