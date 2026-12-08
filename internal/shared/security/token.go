// Package security issues and verifies JWTs and hashes credentials.
package security

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type TokenType string

const (
	// TokenUser is issued at login before a tenant is chosen. It can only call
	// /auth/me, /auth/tenants and /auth/switch-tenant.
	TokenUser TokenType = "user"
	// TokenAccess is tenant-bound and is what every business endpoint needs.
	TokenAccess TokenType = "access"
	// TokenRefresh exchanges for a new access token (same tenant).
	TokenRefresh TokenType = "refresh"
	// TokenPlatform is a platform-console (super admin) token. Tenant and user
	// routes reject it; only /api/v1/platform accepts it.
	TokenPlatform TokenType = "platform"
	// TokenPlatformRefresh exchanges for a new platform token.
	TokenPlatformRefresh TokenType = "platform_refresh"
)

type Claims struct {
	Type         TokenType  `json:"typ"`
	TenantID     *uuid.UUID `json:"tid,omitempty"`
	MembershipID *uuid.UUID `json:"mid,omitempty"`
	// SupportSessionID marks an access token issued for a platform support
	// session (platform.support_sessions); it cannot be refreshed.
	SupportSessionID *uuid.UUID `json:"ssn,omitempty"`
	jwt.RegisteredClaims
}

func (c *Claims) UserID() (uuid.UUID, error) { return uuid.Parse(c.Subject) }

type TokenManager struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewTokenManager(secret []byte, issuer string, accessTTL, refreshTTL time.Duration) *TokenManager {
	return &TokenManager{secret: secret, issuer: issuer, accessTTL: accessTTL, refreshTTL: refreshTTL}
}

type IssuedToken struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (m *TokenManager) issue(typ TokenType, userID uuid.UUID, tenantID, membershipID *uuid.UUID, ttl time.Duration) (IssuedToken, error) {
	return m.issueClaims(Claims{Type: typ, TenantID: tenantID, MembershipID: membershipID}, userID, ttl)
}

func (m *TokenManager) issueClaims(claims Claims, userID uuid.UUID, ttl time.Duration) (IssuedToken, error) {
	now := time.Now()
	exp := now.Add(ttl)
	claims = Claims{
		Type:             claims.Type,
		TenantID:         claims.TenantID,
		MembershipID:     claims.MembershipID,
		SupportSessionID: claims.SupportSessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			ID:        uuid.NewString(),
		},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	return IssuedToken{Token: s, ExpiresAt: exp}, err
}

func (m *TokenManager) IssueUser(userID uuid.UUID) (IssuedToken, error) {
	return m.issue(TokenUser, userID, nil, nil, m.accessTTL)
}

func (m *TokenManager) IssueAccess(userID, tenantID, membershipID uuid.UUID) (IssuedToken, error) {
	return m.issue(TokenAccess, userID, &tenantID, &membershipID, m.accessTTL)
}

func (m *TokenManager) IssueRefresh(userID, tenantID, membershipID uuid.UUID) (IssuedToken, error) {
	return m.issue(TokenRefresh, userID, &tenantID, &membershipID, m.refreshTTL)
}

// IssueSupportAccess issues a tenant access token for a support session. It
// lives until the session ends (at most ttl) and has no refresh token.
func (m *TokenManager) IssueSupportAccess(userID, tenantID, membershipID, sessionID uuid.UUID, ttl time.Duration) (IssuedToken, error) {
	return m.issueClaims(Claims{Type: TokenAccess, TenantID: &tenantID, MembershipID: &membershipID,
		SupportSessionID: &sessionID}, userID, ttl)
}

func (m *TokenManager) IssuePlatform(userID uuid.UUID) (IssuedToken, error) {
	return m.issue(TokenPlatform, userID, nil, nil, m.accessTTL)
}

func (m *TokenManager) IssuePlatformRefresh(userID uuid.UUID) (IssuedToken, error) {
	// Console sessions are shorter-lived than tenant sessions.
	ttl := m.refreshTTL
	if ttl > 12*time.Hour {
		ttl = 12 * time.Hour
	}
	return m.issue(TokenPlatformRefresh, userID, nil, nil, ttl)
}

var ErrInvalidToken = errors.New("invalid token")

// Parse verifies the signature, issuer and expiry, and returns the claims.
func (m *TokenManager) Parse(raw string) (*Claims, error) {
	claims := &Claims{}
	tok, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method %v", t.Header["alg"])
		}
		return m.secret, nil
	}, jwt.WithIssuer(m.issuer), jwt.WithExpirationRequired(), jwt.WithValidMethods([]string{"HS256"}))
	if err != nil || !tok.Valid {
		return nil, ErrInvalidToken
	}
	if _, err := claims.UserID(); err != nil {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
