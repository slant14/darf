package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
)

// Options carries cookie/security settings resolved from config.
type Options struct {
	CookieSecure bool
	CookieDomain string
}

// Service holds auth business logic: credential checks and token issuance.
type Service struct {
	auth  *Authenticator
	store IdentityStore
	opts  Options
}

func NewService(a *Authenticator, store IdentityStore, opts Options) *Service {
	return &Service{auth: a, store: store, opts: opts}
}

// TokenPair is the result of a successful auth action.
type TokenPair struct {
	Access     string
	Refresh    string
	Instructor *domain.Instructor
}

// SignupInput is the self-serve instructor registration payload.
type SignupInput struct {
	Email    string
	Password string
	NameRU   string
	NameEN   *string
	Sport    domain.Sport
}

func (s *Service) Signup(ctx context.Context, in SignupInput) (*TokenPair, error) {
	in.Email = normalizeEmail(in.Email)
	if err := validateEmail(in.Email); err != nil {
		return nil, err
	}
	if len(in.Password) < 8 {
		return nil, httpx.ErrValidation("password must be at least 8 characters")
	}
	if strings.TrimSpace(in.NameRU) == "" {
		return nil, httpx.ErrValidation("name_ru is required")
	}
	if !in.Sport.Valid() {
		return nil, httpx.ErrValidation("sport must be 'soccer' or 'boxing'")
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, httpx.ErrInternal()
	}

	inst, err := s.store.CreateInstructor(ctx, domain.NewInstructor{
		Email:        in.Email,
		PasswordHash: hash,
		NameRU:       strings.TrimSpace(in.NameRU),
		NameEN:       in.NameEN,
		Sport:        in.Sport,
		AccentColor:  defaultAccent(in.Sport),
		Role:         domain.RoleInstructor,
		Status:       domain.StatusPending, // gated by admin approval
		Verified:     false,
	})
	if err != nil {
		if errors.Is(err, domain.ErrEmailTaken) {
			return nil, httpx.ErrConflict("email already registered")
		}
		return nil, err
	}
	return s.issue(inst)
}

// Login verifies credentials and issues tokens. Pending/suspended accounts still
// receive a session; downstream RequireActive gates their access and /me reports
// the status so the portal can render the right state.
func (s *Service) Login(ctx context.Context, email, password string) (*TokenPair, error) {
	email = normalizeEmail(email)
	inst, err := s.store.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, httpx.ErrUnauthorized("invalid email or password")
		}
		return nil, err
	}
	if !CheckPassword(inst.PasswordHash, password) {
		return nil, httpx.ErrUnauthorized("invalid email or password")
	}
	return s.issue(inst)
}

// Refresh validates a refresh token and mints a fresh access token plus a
// rotated refresh token, re-reading role/status from the store.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (*TokenPair, error) {
	claims, err := s.auth.ParseRefresh(refreshToken)
	if err != nil {
		return nil, httpx.ErrUnauthorized("invalid or expired refresh token")
	}
	inst, err := s.store.GetByID(ctx, claims.Subject)
	if err != nil {
		return nil, httpx.ErrUnauthorized("account no longer exists")
	}
	return s.issue(inst)
}

func (s *Service) issue(inst *domain.Instructor) (*TokenPair, error) {
	access, err := s.auth.IssueAccess(inst.ID, inst.Role, inst.Status)
	if err != nil {
		return nil, httpx.ErrInternal()
	}
	refresh, err := s.auth.IssueRefresh(inst.ID)
	if err != nil {
		return nil, httpx.ErrInternal()
	}
	return &TokenPair{Access: access, Refresh: refresh, Instructor: inst}, nil
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func validateEmail(e string) error {
	at := strings.IndexByte(e, '@')
	if at <= 0 || at == len(e)-1 || strings.Contains(e, " ") {
		return httpx.ErrValidation("invalid email address")
	}
	if !strings.Contains(e[at+1:], ".") {
		return httpx.ErrValidation("invalid email address")
	}
	return nil
}

// defaultAccent seeds a discipline-appropriate accent for new signups
// (soccer=blue family, boxing=red family), overridable later in profile.
func defaultAccent(sport domain.Sport) string {
	if sport == domain.SportBoxing {
		return "#B71C1C"
	}
	return "#3A6EA5"
}
