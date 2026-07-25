package auth

import (
	"context"

	"github.com/darf/portal/internal/domain"
)

// Principal is the authenticated identity derived from an access token.
type Principal struct {
	ID     string
	Role   domain.Role
	Status domain.Status
}

func (p Principal) IsAdmin() bool  { return p.Role == domain.RoleAdmin }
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
// by instructors.Repo and wired in main, keeping auth free of a dependency on
// the instructors package (no import cycle).
type IdentityStore interface {
	GetByEmail(ctx context.Context, email string) (*domain.Instructor, error)
	GetByID(ctx context.Context, id string) (*domain.Instructor, error)
	CreateInstructor(ctx context.Context, in domain.NewInstructor) (*domain.Instructor, error)
}
