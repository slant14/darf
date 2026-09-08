package auth

import (
	"net/http"
	"strings"

	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
)

// Middleware bundles the authenticator so RBAC handlers can verify tokens.
type Middleware struct {
	auth *Authenticator
}

func NewMiddleware(a *Authenticator) *Middleware { return &Middleware{auth: a} }

// RequireAuth validates the Bearer access token and injects the Principal.
func (m *Middleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := bearerToken(r)
		if raw == "" {
			httpx.WriteError(w, r, httpx.ErrUnauthorized("missing bearer token"))
			return
		}
		claims, err := m.auth.ParseAccess(raw)
		if err != nil {
			httpx.WriteError(w, r, httpx.ErrUnauthorized("invalid or expired token"))
			return
		}
		p := Principal{ID: claims.Subject, ClubID: claims.ClubID, Role: claims.Role, Status: claims.Status}
		next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), p)))
	})
}

// RequireActive rejects principals that are not active (pending/suspended).
// Admins are always considered active.
func (m *Middleware) RequireActive(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := MustPrincipal(r.Context())
		if !p.IsActive() {
			msg := "account is not active"
			if p.Status == domain.StatusPending {
				msg = "account is pending admin approval"
			}
			httpx.WriteError(w, r, httpx.ErrForbidden(msg))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole enforces one of the given roles (e.g. admin-only routes, or
// owner-only actions such as ordering codes).
func (m *Middleware) RequireRole(roles ...domain.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := MustPrincipal(r.Context())
			for _, role := range roles {
				if p.Role == role {
					next.ServeHTTP(w, r)
					return
				}
			}
			httpx.WriteError(w, r, httpx.ErrForbidden("insufficient permissions"))
		})
	}
}

// RequireClub rejects principals with no club (platform admins) on endpoints
// that only make sense inside a club.
func (m *Middleware) RequireClub(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if MustPrincipal(r.Context()).ClubID == "" {
			httpx.WriteError(w, r, httpx.ErrForbidden("this endpoint belongs to a club account"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h == "" {
		return ""
	}
	const prefix = "Bearer "
	if len(h) > len(prefix) && strings.EqualFold(h[:len(prefix)], prefix) {
		return strings.TrimSpace(h[len(prefix):])
	}
	return ""
}
