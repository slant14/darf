package auth

import (
	"context"

	"github.com/darf/portal/internal/domain"
)

// Principal is the authenticated identity derived from an access token. ClubID
// is empty only for DARF platform admins; every club endpoint scopes its queries
// by it, which is what keeps one club's students invisible to another.
type Principal struct {
	ID     string
	ClubID string
	Role   domain.Role
	Status domain.Status
}

func (p Principal) IsAdmin() bool  { return p.Role == domain.RoleAdmin }
func (p Principal) IsOwner() bool  { return p.Role == domain.RoleOwner }
func (p Principal) IsActive() bool { return p.Status == domain.StatusActive || p.IsAdmin() }

type ctxKey string

const principalKey ctxKey = "auth-principal"

func withPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// FromContext returns the authenticated principal, if any.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}

// MustPrincipal returns the principal; it panics if the handler was not wrapped
// in RequireAuth (a programming error, caught by Recoverer).
func MustPrincipal(ctx context.Context) Principal {
	p, ok := FromContext(ctx)
	if !ok {
		panic("auth: MustPrincipal called without RequireAuth")
	}
	return p
}

// IdentityStore is the minimal persistence surface auth needs. It is implemented
// by clubs.Repo and wired in main, keeping auth free of a dependency on the
// clubs package (no import cycle).
type IdentityStore interface {
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	GetUserByID(ctx context.Context, id string) (*domain.User, error)
	GetClub(ctx context.Context, id string) (*domain.Club, error)
	// RegisterClub creates the club and its owner account in one transaction:
	// a club without an owner (or the reverse) must never exist.
	RegisterClub(ctx context.Context, club domain.NewClub, owner domain.NewUser) (*domain.User, *domain.Club, error)
}
