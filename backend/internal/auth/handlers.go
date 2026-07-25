package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/view"
)

const refreshCookieName = "darf_refresh"
const refreshCookiePath = "/api/v1/auth"

// Handler serves the auth endpoints.
type Handler struct {
	svc  *Service
	auth *Authenticator
	opts Options
}

func NewHandler(svc *Service, a *Authenticator, opts Options) *Handler {
	return &Handler{svc: svc, auth: a, opts: opts}
}

type authResponse struct {
	AccessToken string             `json:"access_token"`
	TokenType   string             `json:"token_type"`
	ExpiresIn   int                `json:"expires_in"`
	Instructor  view.InstructorDTO `json:"instructor"`
}

func (h *Handler) writeAuth(w http.ResponseWriter, r *http.Request, status int, pair *TokenPair) {
	h.setRefreshCookie(w, pair.Refresh)
	httpx.JSON(w, r, status, authResponse{
		AccessToken: pair.Access,
		TokenType:   "Bearer",
		ExpiresIn:   int(h.auth.AccessTTL().Seconds()),
		Instructor:  view.NewInstructorDTO(pair.Instructor, true),
	})
}

type signupRequest struct {
	Email    string       `json:"email"`
	Password string       `json:"password"`
	NameRU   string       `json:"name_ru"`
	NameEN   *string      `json:"name_en"`
	Sport    domain.Sport `json:"sport"`
}

func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	var req signupRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	pair, err := h.svc.Signup(r.Context(), SignupInput{
		Email: req.Email, Password: req.Password,
		NameRU: req.NameRU, NameEN: req.NameEN, Sport: req.Sport,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeAuth(w, r, http.StatusCreated, pair)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	pair, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeAuth(w, r, http.StatusOK, pair)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(refreshCookieName)
	if err != nil || c.Value == "" {
		httpx.WriteError(w, r, httpx.ErrUnauthorized("missing refresh token"))
		return
	}
	pair, err := h.svc.Refresh(r.Context(), c.Value)
	if err != nil {
		h.clearRefreshCookie(w)
		httpx.WriteError(w, r, err)
		return
	}
	h.writeAuth(w, r, http.StatusOK, pair)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	h.clearRefreshCookie(w)
	httpx.JSON(w, r, http.StatusOK, map[string]string{"status": "logged_out"})
}

// Me returns the current identity with fresh role/status from the store.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p := MustPrincipal(r.Context())
	inst, err := h.svc.store.GetByID(r.Context(), p.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, r, httpx.ErrUnauthorized("account no longer exists"))
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewInstructorDTO(inst, true))
}

func (h *Handler) setRefreshCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     refreshCookiePath,
		Domain:   h.opts.CookieDomain,
		Expires:  time.Now().Add(h.auth.RefreshTTL()),
		MaxAge:   int(h.auth.RefreshTTL().Seconds()),
		HttpOnly: true,
		Secure:   h.opts.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     refreshCookiePath,
		Domain:   h.opts.CookieDomain,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.opts.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}
