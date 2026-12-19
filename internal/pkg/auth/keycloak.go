package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
)

type Validator struct {
	jwksURL       string
	jwksCache     *jwk.Cache
	issuer        string
	requiredRole  string
	devBypassAuth bool
}

func NewValidator(ctx context.Context, keycloakURL, realm, issuer, requiredRole string, devBypassAuth bool) (*Validator, error) {
	base := fmt.Sprintf("%s/realms/%s", strings.TrimRight(keycloakURL, "/"), realm)
	jwksURL := base + "/protocol/openid-connect/certs"
	if issuer == "" {
		issuer = base
	}

	cache := jwk.NewCache(ctx)
	if err := cache.Register(jwksURL, jwk.WithMinRefreshInterval(15*time.Minute)); err != nil {
		return nil, fmt.Errorf("failed to register JWKS URL: %w", err)
	}
	return &Validator{
		jwksURL:       jwksURL,
		jwksCache:     cache,
		issuer:        issuer,
		requiredRole:  requiredRole,
		devBypassAuth: devBypassAuth,
	}, nil
}

// Validate verifies the token's signature, expiry and issuer (and the required
// role, if one is configured) and returns an identity for the user: the email
// claim, else preferred_username, else the subject.
//
// With devBypassAuth the signature is not verified. Local development only.
func (v *Validator) Validate(ctx context.Context, bearerToken string) (string, error) {
	rawToken := strings.TrimPrefix(bearerToken, "Bearer ")

	if v.devBypassAuth {
		return identityFromClaims(rawToken)
	}

	keySet, err := v.jwksCache.Get(ctx, v.jwksURL)
	if err != nil {
		return "", fmt.Errorf("failed to retrieve JWKS: %w", err)
	}
	token, err := jwt.Parse([]byte(rawToken),
		jwt.WithKeySet(keySet),
		jwt.WithValidate(true),
		jwt.WithIssuer(v.issuer),
	)
	if err != nil {
		return "", fmt.Errorf("invalid token: %w", err)
	}
	if v.requiredRole != "" {
		if err := checkRole(token, v.requiredRole); err != nil {
			return "", err
		}
	}

	for _, claim := range []string{"email", "preferred_username"} {
		if raw, ok := token.Get(claim); ok {
			if s, ok := raw.(string); ok && s != "" {
				return s, nil
			}
		}
	}
	if sub := token.Subject(); sub != "" {
		return sub, nil
	}
	return "", errors.New("token has no usable identity claim")
}

func checkRole(token jwt.Token, role string) error {
	raw, ok := token.Get("realm_access")
	if !ok {
		return errors.New("realm_access claim missing")
	}
	realmAccess, ok := raw.(map[string]any)
	if !ok {
		return errors.New("realm_access claim has unexpected type")
	}
	roles, ok := realmAccess["roles"].([]any)
	if !ok {
		return errors.New("realm_access.roles claim missing or has unexpected type")
	}
	for _, r := range roles {
		if s, ok := r.(string); ok && s == role {
			return nil
		}
	}
	return fmt.Errorf("required role %q not present", role)
}

func identityFromClaims(rawToken string) (string, error) {
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 {
		return "", errors.New("malformed JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", errors.New("failed to decode JWT payload")
	}
	var claims struct {
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
		Subject           string `json:"sub"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", errors.New("failed to parse JWT claims")
	}
	for _, s := range []string{claims.Email, claims.PreferredUsername, claims.Subject} {
		if s != "" {
			return s, nil
		}
	}
	return "", errors.New("token has no usable identity claim")
}
