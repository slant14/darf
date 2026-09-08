package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/darf/portal/internal/domain"
)

// tokenType distinguishes short-lived access tokens from long-lived refresh
// tokens so one can never be used in place of the other.
type tokenType string

const (
	tokenAccess  tokenType = "access"
	tokenRefresh tokenType = "refresh"
)

// Claims is the JWT payload. Role/Status ride on the access token so middleware
// can authorise without a DB hit; they are re-read from the store on refresh so
// suspension/approval takes effect within one access-token lifetime.
type Claims struct {
	Type   tokenType     `json:"typ"`
	ClubID string        `json:"club,omitempty"`
	Role   domain.Role   `json:"role,omitempty"`
	Status domain.Status `json:"status,omitempty"`
	jwt.RegisteredClaims
}

// Authenticator mints and verifies JWTs.
type Authenticator struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewAuthenticator(secret []byte, accessTTL, refreshTTL time.Duration) *Authenticator {
	return &Authenticator{secret: secret, accessTTL: accessTTL, refreshTTL: refreshTTL}
}

func (a *Authenticator) AccessTTL() time.Duration  { return a.accessTTL }
func (a *Authenticator) RefreshTTL() time.Duration { return a.refreshTTL }

func (a *Authenticator) IssueAccess(sub, clubID string, role domain.Role, status domain.Status) (string, error) {
	now := time.Now()
	claims := Claims{
		Type:   tokenAccess,
		ClubID: clubID,
		Role:   role,
		Status: status,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(a.accessTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.secret)
}

func (a *Authenticator) IssueRefresh(sub string) (string, error) {
	now := time.Now()
	claims := Claims{
		Type: tokenRefresh,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(a.refreshTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.secret)
}

var errWrongTokenType = errors.New("wrong token type")

func (a *Authenticator) parse(token string, want tokenType) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return a.secret, nil
	})
	if err != nil {
		return nil, err
	}
	if claims.Type != want {
		return nil, errWrongTokenType
	}
	return claims, nil
}

// ParseAccess verifies an access token and returns its claims.
func (a *Authenticator) ParseAccess(token string) (*Claims, error) {
	return a.parse(token, tokenAccess)
}

// ParseRefresh verifies a refresh token and returns its claims.
func (a *Authenticator) ParseRefresh(token string) (*Claims, error) {
	return a.parse(token, tokenRefresh)
}
