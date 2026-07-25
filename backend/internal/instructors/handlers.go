package instructors

import (
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/darf/portal/internal/auth"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/view"
)

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Handler serves instructor self-service and admin management endpoints.
type Handler struct {
	repo *Repo
}

func NewHandler(repo *Repo) *Handler { return &Handler{repo: repo} }

// ---- Self service -----------------------------------------------------------

func (h *Handler) GetProfile(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	inst, err := h.repo.GetByID(r.Context(), p.ID)
	if err != nil {
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewInstructorDTO(inst, true))
}

type profilePatch struct {
	NameRU      *string `json:"name_ru"`
	NameEN      *string `json:"name_en"`
	BioRU       *string `json:"bio_ru"`
	BioEN       *string `json:"bio_en"`
	AvatarURL   *string `json:"avatar_url"`
	AccentColor *string `json:"accent_color"`
	Sport       *string `json:"sport"`
}

func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	var req profilePatch
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	up := ProfileUpdate{
		NameRU: req.NameRU, NameEN: req.NameEN, BioRU: req.BioRU,
		BioEN: req.BioEN, AvatarURL: req.AvatarURL, AccentColor: req.AccentColor,
	}
	if req.AccentColor != nil && !hexColor.MatchString(*req.AccentColor) {
		httpx.WriteError(w, r, httpx.ErrValidation("accent_color must be a #RRGGBB hex value"))
		return
	}
	if req.Sport != nil {
		s := domain.Sport(*req.Sport)
		if !s.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("sport must be 'soccer' or 'boxing'"))
			return
		}
		up.Sport = &s
	}
	inst, err := h.repo.UpdateProfile(r.Context(), p.ID, up)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrValidation("name_ru cannot be empty"))
			return
		}
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewInstructorDTO(inst, true))
}

type passwordChange struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	var req passwordChange
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if len(req.NewPassword) < 8 {
		httpx.WriteError(w, r, httpx.ErrValidation("new password must be at least 8 characters"))
		return
	}
	inst, err := h.repo.GetByID(r.Context(), p.ID)
	if err != nil {
		writeRepoErr(w, r, err)
		return
	}
	if !auth.CheckPassword(inst.PasswordHash, req.CurrentPassword) {
		httpx.WriteError(w, r, httpx.ErrUnauthorized("current password is incorrect"))
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrInternal())
		return
	}
	if err := h.repo.UpdatePassword(r.Context(), p.ID, hash); err != nil {
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]string{"status": "password_changed"})
}

// ---- Admin ------------------------------------------------------------------

func (h *Handler) AdminList(w http.ResponseWriter, r *http.Request) {
	limit := httpx.LimitParam(r, 20, 100)
	f := ListFilter{}
	if s := r.URL.Query().Get("status"); s != "" {
		st := domain.Status(s)
		if !st.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid status filter"))
			return
		}
		f.Status = st
	}
	if role := r.URL.Query().Get("role"); role != "" {
		rl := domain.Role(role)
		if !rl.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid role filter"))
			return
		}
		f.Role = rl
	}
	cur, hasCur, err := httpx.DecodeCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var ct *time.Time
	if hasCur {
		ct = &cur.CreatedAt
	}
	rows, err := h.repo.List(r.Context(), f, ct, cur.ID, limit+1)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]view.InstructorDTO, 0, limit)
	var next *string
	for idx, in := range rows {
		if idx == limit {
			c := httpx.Cursor{CreatedAt: rows[idx-1].CreatedAt, ID: rows[idx-1].ID}.Encode()
			next = &c
			break
		}
		items = append(items, view.NewInstructorDTO(in, true))
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.InstructorDTO]{Items: items, NextCursor: next})
}

func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, domain.StatusActive)
}

func (h *Handler) Suspend(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, domain.StatusSuspended)
}

func (h *Handler) transition(w http.ResponseWriter, r *http.Request, status domain.Status) {
	id := chi.URLParam(r, "id")
	inst, err := h.repo.SetStatus(r.Context(), id, status)
	if err != nil {
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewInstructorDTO(inst, true))
}

type adminPatch struct {
	Verified *bool   `json:"verified"`
	Role     *string `json:"role"`
	NameRU   *string `json:"name_ru"`
	NameEN   *string `json:"name_en"`
}

func (h *Handler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req adminPatch
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	up := AdminUpdate{Verified: req.Verified, NameRU: req.NameRU, NameEN: req.NameEN}
	if req.Role != nil {
		rl := domain.Role(*req.Role)
		if !rl.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("role must be 'instructor' or 'admin'"))
			return
		}
		up.Role = &rl
	}
	inst, err := h.repo.AdminUpdate(r.Context(), id, up)
	if err != nil {
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewInstructorDTO(inst, true))
}

func writeRepoErr(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		httpx.WriteError(w, r, httpx.ErrNotFound("instructor not found"))
		return
	}
	httpx.WriteError(w, r, err)
}
