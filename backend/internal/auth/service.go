package auth

import (
	"context"
	"errors"
	"regexp"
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

// TokenPair is the result of a successful auth action. Club is nil for platform
// admins, who belong to no club.
type TokenPair struct {
	Access  string
	Refresh string
	User    *domain.User
	Club    *domain.Club
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// SignupInput registers a club and its owner account in one step: the person
// signing up is always the club's first account.
type SignupInput struct {
	ClubName       string
	City           string
	Plan           domain.BillingPlan
	PrimaryColor   string
	SecondaryColor string
	Name           string
	Email          string
	Password       string
}

func (s *Service) Signup(ctx context.Context, in SignupInput) (*TokenPair, error) {
	in.Email = normalizeEmail(in.Email)
	if err := validateEmail(in.Email); err != nil {
		return nil, err
	}
	if len(in.Password) < 8 {
		return nil, httpx.ErrValidation("password must be at least 8 characters")
	}
	if strings.TrimSpace(in.ClubName) == "" {
		return nil, httpx.ErrValidation("club_name is required")
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, httpx.ErrValidation("name is required")
	}
	if in.Plan == "" {
		in.Plan = domain.PlanMonthly
	}
	if !in.Plan.Valid() {
		return nil, httpx.ErrValidation("plan must be 'monthly' or 'yearly'")
	}
	// Kit colours are optional at sign-up; the club picks them properly in
	// settings, so anything invalid here falls back to the default palette.
	if !hexColor.MatchString(in.PrimaryColor) {
		in.PrimaryColor = "#1877E0"
	}
	if !hexColor.MatchString(in.SecondaryColor) {
		in.SecondaryColor = "#0B1F3A"
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, httpx.ErrInternal()
	}

	user, club, err := s.store.RegisterClub(ctx,
		domain.NewClub{
			Name:           strings.TrimSpace(in.ClubName),
			City:           nilIfBlank(in.City),
			Plan:           in.Plan,
			PrimaryColor:   strings.ToUpper(in.PrimaryColor),
			SecondaryColor: strings.ToUpper(in.SecondaryColor),
			Status:         domain.StatusPending, // gated by DARF approval
		},
		domain.NewUser{
			Email:        in.Email,
			PasswordHash: hash,
			Name:         strings.TrimSpace(in.Name),
			Role:         domain.RoleOwner,
			Status:       domain.StatusPending,
		})
	if err != nil {
		if errors.Is(err, domain.ErrEmailTaken) {
			return nil, httpx.ErrConflict("email already registered")
		}
		return nil, err
	}
	return s.issue(user, club)
}

// Login verifies credentials and issues tokens. Pending/suspended accounts still
// receive a session; downstream RequireActive gates their access and /me reports
// the status so the portal can render the right state.
func (s *Service) Login(ctx context.Context, email, password string) (*TokenPair, error) {
	email = normalizeEmail(email)
	user, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, httpx.ErrUnauthorized("invalid email or password")
		}
		return nil, err
	}
	if !CheckPassword(user.PasswordHash, password) {
		return nil, httpx.ErrUnauthorized("invalid email or password")
	}
	club, err := s.clubOf(ctx, user)
	if err != nil {
		return nil, err
	}
	return s.issue(user, club)
}

// Refresh validates a refresh token and mints a fresh access token plus a
// rotated refresh token, re-reading role/status from the store.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (*TokenPair, error) {
	claims, err := s.auth.ParseRefresh(refreshToken)
	if err != nil {
		return nil, httpx.ErrUnauthorized("invalid or expired refresh token")
	}
	user, err := s.store.GetUserByID(ctx, claims.Subject)
	if err != nil {
		return nil, httpx.ErrUnauthorized("account no longer exists")
	}
	club, err := s.clubOf(ctx, user)
	if err != nil {
		return nil, err
	}
	return s.issue(user, club)
}

// clubOf loads the club a user belongs to (nil for platform admins).
func (s *Service) clubOf(ctx context.Context, u *domain.User) (*domain.Club, error) {
	if u.ClubID == nil {
		return nil, nil
	}
	club, err := s.store.GetClub(ctx, *u.ClubID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return club, nil
}

// EffectiveStatus is the account status the portal should act on: a suspended
// club suspends every account inside it, however those accounts are marked.
func EffectiveStatus(u *domain.User, c *domain.Club) domain.Status {
	if c == nil || u.Role == domain.RoleAdmin {
		return u.Status
	}
	if c.Status != domain.StatusActive {
		return c.Status
	}
	return u.Status
}

func (s *Service) issue(user *domain.User, club *domain.Club) (*TokenPair, error) {
	clubID := ""
	if user.ClubID != nil {
		clubID = *user.ClubID
	}
	access, err := s.auth.IssueAccess(user.ID, clubID, user.Role, EffectiveStatus(user, club))
	if err != nil {
		return nil, httpx.ErrInternal()
	}
	refresh, err := s.auth.IssueRefresh(user.ID)
	if err != nil {
		return nil, httpx.ErrInternal()
	}
	return &TokenPair{Access: access, Refresh: refresh, User: user, Club: club}, nil
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func nilIfBlank(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	t := strings.TrimSpace(s)
	return &t
}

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
