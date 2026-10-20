package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
)

const sessionDuration = 7 * 24 * time.Hour

var (
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrInvalidInput       = errors.New("invalid input")
)

type User struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type userRecord struct {
	User
	PasswordHash string
}

type Repository interface {
	CreateUser(context.Context, uuid.UUID, string, string) (User, error)
	FindUserByEmail(context.Context, string) (userRecord, error)
	CreateSession(context.Context, uuid.UUID, [32]byte, time.Time) error
	FindUserByTokenHash(context.Context, [32]byte, time.Time) (User, error)
	DeleteSession(context.Context, [32]byte) error
}

type Service struct {
	repo      Repository
	dummyHash string
	now       func() time.Time
}

func NewService(repo Repository) (*Service, error) {
	dummy, err := hashPassword("constant dummy password used for timing")
	if err != nil {
		return nil, fmt.Errorf("initialize password verifier: %w", err)
	}
	return &Service{repo: repo, dummyHash: dummy, now: time.Now}, nil
}

func (s *Service) Register(ctx context.Context, email, password string) (User, error) {
	email = normalizeEmail(email)
	if !validEmail(email) || !validPassword(password) {
		return User{}, ErrInvalidInput
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}
	return s.repo.CreateUser(ctx, uuid.New(), email, hash)
}

func (s *Service) Login(ctx context.Context, email, password string) (User, string, error) {
	email = normalizeEmail(email)
	if !validEmail(email) || !validPassword(password) {
		return User{}, "", ErrInvalidCredentials
	}
	record, err := s.repo.FindUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUnauthorized) {
			_ = verifyPassword(s.dummyHash, password)
			return User{}, "", ErrInvalidCredentials
		}
		return User{}, "", fmt.Errorf("find user: %w", err)
	}
	if !verifyPassword(record.PasswordHash, password) {
		return User{}, "", ErrInvalidCredentials
	}

	rawToken := make([]byte, 32)
	if _, err := rand.Read(rawToken); err != nil {
		return User{}, "", fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(rawToken)
	if err := s.repo.CreateSession(ctx, record.ID, sha256.Sum256([]byte(token)), s.now().Add(sessionDuration)); err != nil {
		return User{}, "", fmt.Errorf("create session: %w", err)
	}
	return record.User, token, nil
}

func (s *Service) UserForToken(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, ErrUnauthorized
	}
	return s.repo.FindUserByTokenHash(ctx, sha256.Sum256([]byte(token)), s.now())
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.DeleteSession(ctx, sha256.Sum256([]byte(token)))
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validEmail(email string) bool {
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email && address.Name == "" && strings.Contains(email, "@")
}

func validPassword(password string) bool {
	n := utf8.RuneCountInString(password)
	return utf8.ValidString(password) && n >= 12 && n <= 128
}

const (
	argonMemory      uint32 = 64 * 1024
	argonIterations  uint32 = 3
	argonParallelism uint8  = 1
	argonSaltLength         = 16
	argonKeyLength          = 32
)

func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallelism, argonKeyLength)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory, argonIterations, argonParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash)), nil
}

func verifyPassword(encoded, password string) bool {
	var memory, iterations uint32
	var parallelism uint8
	var saltText, hashText string
	if _, err := fmt.Sscanf(encoded, "$argon2id$v=19$m=%d,t=%d,p=%d$", &memory, &iterations, &parallelism); err != nil {
		return false
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 {
		return false
	}
	saltText, hashText = parts[4], parts[5]
	salt, err := base64.RawStdEncoding.DecodeString(saltText)
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(hashText)
	if err != nil || len(expected) < 16 || len(expected) > 64 ||
		memory < 8*uint32(parallelism) || memory > 256*1024 ||
		iterations == 0 || iterations > 10 || parallelism == 0 || parallelism > 16 {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
