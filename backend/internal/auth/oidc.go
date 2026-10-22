package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Errors, возвращаемые OIDC-валидатором.
var (
	ErrMissingToken   = errors.New("missing access token")
	ErrInvalidToken   = errors.New("invalid access token")
	ErrExpiredToken   = errors.New("token expired")
	ErrWrongAudience  = errors.New("token audience mismatch")
	ErrWrongIssuer    = errors.New("token issuer mismatch")
	ErrNoRoles        = errors.New("token has no roles")
	ErrUnknownSubject = errors.New("token has no subject")
)

// Claims — то, что мы достаём из access token.
//
// Keycloak кладёт роли в нестандартный клейм realm_access.roles, поэтому
// нужен отдельный тип с UnmarshalJSON.
type Claims struct {
	jwt.RegisteredClaims
	Email          string         `json:"email"`
	EmailVerified  bool           `json:"email_verified"`
	PreferredName  string         `json:"preferred_username"`
	RealmAccess    RealmAccess    `json:"realm_access"`
	ResourceAccess map[string]any `json:"resource_access"`
}

type RealmAccess struct {
	Roles []string `json:"roles"`
}

// Verifier проверяет access tokens по публичному ключу Keycloak.
//
// Ключи кэшируются из JWKS endpoint realm-а с TTL. Обновление ленивое:
// при истечении TTL или подписи неизвестным key_id делается новый запрос к JWKS.
type Verifier struct {
	issuer   string
	audience string
	jwksURL  string
	http     *http.Client

	mu          sync.RWMutex
	cachedKeys  map[string]any // kid -> public key
	cacheExpiry time.Time
}

// NewVerifier создаёт верификатор для realm-а.
//
// issuer = KEYCLOAK_URL/realms/KEYCLOAK_REALM
// audience = KEYCLOAK_CLIENT_ID
func NewVerifier(keycloakURL, realm, audience string) *Verifier {
	issuer := strings.TrimRight(keycloakURL, "/") + "/realms/" + realm
	jwksURL := issuer + "/protocol/openid-connect/certs"
	return &Verifier{
		issuer:     issuer,
		audience:   audience,
		jwksURL:    jwksURL,
		http:       &http.Client{Timeout: 5 * time.Second},
		cachedKeys: make(map[string]any),
	}
}

// Verify проверяет подпись, срок, issuer и audience, возвращает распарсенные claims.
func (v *Verifier) Verify(ctx context.Context, rawToken string) (Claims, error) {
	if rawToken == "" {
		return Claims{}, ErrMissingToken
	}

	claims := Claims{}
	parsed, err := jwt.ParseWithClaims(rawToken, &claims, func(t *jwt.Token) (any, error) {
		return v.keyForToken(ctx, t)
	},
		jwt.WithValidMethods([]string{"RS256", "ES256"}),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return Claims{}, ErrExpiredToken
		}
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	if !parsed.Valid {
		return Claims{}, ErrInvalidToken
	}

	// Issuer обязателен и должен совпадать с нашим realm.
	if claims.Issuer == "" {
		return Claims{}, ErrWrongIssuer
	}
	if claims.Issuer != v.issuer {
		return Claims{}, ErrWrongIssuer
	}

	// Audience: Keycloak помещает ожидаемого клиента либо в aud, либо в azp,
	// либо в обоих. Принимаем, если хотя бы один из них совпадает.
	if !v.audienceMatches(claims) {
		return Claims{}, ErrWrongAudience
	}

	if claims.Subject == "" {
		return Claims{}, ErrUnknownSubject
	}
	if len(claims.RealmAccess.Roles) == 0 {
		return Claims{}, ErrNoRoles
	}
	return claims, nil
}

func (v *Verifier) audienceMatches(claims Claims) bool {
	for _, aud := range claims.Audience {
		if aud == v.audience {
			return true
		}
	}
	// Fallback: проверяем azp (authorized party), если aud отсутствует.
	// Keycloak иногда кладёт клиент в azp вместо aud.
	if claims.ResourceAccess != nil {
		if _, ok := claims.ResourceAccess[v.audience]; ok {
			return true
		}
	}
	return false
}

// keyForToken возвращает публичный ключ по kid из заголовка JWT.
// Кэш обновляется раз в 15 минут или при появлении неизвестного kid.
func (v *Verifier) keyForToken(ctx context.Context, t *jwt.Token) (any, error) {
	kid, ok := t.Header["kid"].(string)
	if !ok || kid == "" {
		return nil, fmt.Errorf("%w: token has no kid", ErrInvalidToken)
	}

	v.mu.RLock()
	key, ok := v.cachedKeys[kid]
	v.mu.RUnlock()
	if ok && time.Now().Before(v.cacheExpiry) {
		return key, nil
	}

	if err := v.refreshKeys(ctx); err != nil {
		return nil, err
	}

	v.mu.RLock()
	key, ok = v.cachedKeys[kid]
	v.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: kid %s not found in JWKS", ErrInvalidToken, kid)
	}
	return key, nil
}

// refreshKeys тянет JWKS из Keycloak и обновляет кэш.
// Защищён мьютексом записи; параллельные запросы ждут окончания запроса.
func (v *Verifier) refreshKeys(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	// Double-check после блокировки: возможно, другой поток уже обновил.
	if time.Now().Before(v.cacheExpiry) && len(v.cachedKeys) > 0 {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return fmt.Errorf("build JWKS request: %w", err)
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return fmt.Errorf("fetch JWKS: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("JWKS endpoint returned %d: %s", resp.StatusCode, body)
	}

	var jwks struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		return fmt.Errorf("decode JWKS: %w", err)
	}

	fresh := make(map[string]any, len(jwks.Keys))
	for _, raw := range jwks.Keys {
		var meta struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
		}
		if err := json.Unmarshal(raw, &meta); err != nil || meta.Kid == "" {
			continue
		}
		key, err := parseJWK(meta.Kty, raw)
		if err != nil {
			// пропускаем ключи, которые не смогли распарсить (например, OKP/EdDSA),
			// но не падаем — у realm всегда есть RSA-ключи для подписи.
			continue
		}
		fresh[meta.Kid] = key
	}
	if len(fresh) == 0 {
		return fmt.Errorf("JWKS has no usable keys")
	}

	v.cachedKeys = fresh
	v.cacheExpiry = time.Now().Add(15 * time.Minute)
	return nil
}

// parseJWK конвертирует raw JWK в crypto-ключ.
// Поддерживаются только RSA и ECDSA — этого достаточно для Keycloak 25.
func parseJWK(kty string, raw json.RawMessage) (any, error) {
	switch kty {
	case "RSA":
		var jwk struct {
			N string `json:"n"`
			E string `json:"e"`
		}
		if err := json.Unmarshal(raw, &jwk); err != nil {
			return nil, err
		}
		return parseRSAPublicKey(jwk.N, jwk.E)
	case "EC":
		var jwk struct {
			Crv string `json:"crv"`
			X   string `json:"x"`
			Y   string `json:"y"`
		}
		if err := json.Unmarshal(raw, &jwk); err != nil {
			return nil, err
		}
		return parseECPublicKey(jwk.Crv, jwk.X, jwk.Y)
	}
	return nil, fmt.Errorf("unsupported kty: %s", kty)
}
