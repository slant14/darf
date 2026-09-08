package clubs

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/darf/portal/internal/auth"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/view"
)

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Handler serves account self-service, club settings, trainers, and the admin
// club queue.
type Handler struct {
	repo *Repo
}

func NewHandler(repo *Repo) *Handler { return &Handler{repo: repo} }

// ---- account self-service ---------------------------------------------------

func (h *Handler) GetProfile(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	u, err := h.repo.GetUserByID(r.Context(), p.ID)
	if err != nil {
		writeErr(w, r, err, "account not found")
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewUserDTO(u, true))
}

type profilePatch struct {
	Name *string `json:"name"`
}

func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	var req profilePatch
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if req.Name == nil {
		httpx.JSON(w, r, http.StatusOK, nil)
		return
	}
	u, err := h.repo.UpdateUserName(r.Context(), p.ID, *req.Name)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrValidation("name cannot be empty"))
			return
		}
		writeErr(w, r, err, "account not found")
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewUserDTO(u, true))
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
	u, err := h.repo.GetUserByID(r.Context(), p.ID)
	if err != nil {
		writeErr(w, r, err, "account not found")
		return
	}
	if !auth.CheckPassword(u.PasswordHash, req.CurrentPassword) {
		httpx.WriteError(w, r, httpx.ErrUnauthorized("current password is incorrect"))
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrInternal())
		return
	}
	if err := h.repo.UpdatePassword(r.Context(), p.ID, hash); err != nil {
		writeErr(w, r, err, "account not found")
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]string{"status": "password_changed"})
}

// ---- club settings ----------------------------------------------------------

func (h *Handler) GetClub(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	c, err := h.repo.GetClub(r.Context(), p.ClubID)
	if err != nil {
		writeErr(w, r, err, "club not found")
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewClubDTO(c))
}

type clubPatch struct {
	Name           *string `json:"name"`
	City           *string `json:"city"`
	PrimaryColor   *string `json:"primary_color"`
	SecondaryColor *string `json:"secondary_color"`
	LogoURL        *string `json:"logo_url"`
	Plan           *string `json:"plan"`
}

func (h *Handler) UpdateClub(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	var req clubPatch
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	up := ClubUpdate{Name: req.Name, City: req.City, LogoURL: req.LogoURL}
	for _, c := range []*string{req.PrimaryColor, req.SecondaryColor} {
		if c != nil && !hexColor.MatchString(*c) {
			httpx.WriteError(w, r, httpx.ErrValidation("colours must be #RRGGBB hex values"))
			return
		}
	}
	up.PrimaryColor, up.SecondaryColor = req.PrimaryColor, req.SecondaryColor
	if req.Plan != nil {
		plan := domain.BillingPlan(*req.Plan)
		if !plan.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("plan must be 'monthly' or 'yearly'"))
			return
		}
		// Only the owner signs the club up to a different subscription.
		if !p.IsOwner() {
			httpx.WriteError(w, r, httpx.ErrForbidden("only the club owner can change the plan"))
			return
		}
		up.Plan = &plan
	}
	c, err := h.repo.UpdateClub(r.Context(), p.ClubID, up)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrValidation("club name cannot be empty"))
			return
		}
		writeErr(w, r, err, "club not found")
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewClubDTO(c))
}

// ListUsers returns the accounts attached to the caller's club.
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	users, err := h.repo.ListClubUsers(r.Context(), p.ClubID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]view.UserDTO, 0, len(users))
	for _, u := range users {
		items = append(items, view.NewUserDTO(u, true))
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.UserDTO]{Items: items})
}

// ---- trainers ---------------------------------------------------------------

func (h *Handler) ListTrainers(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	rows, err := h.repo.ListTrainers(r.Context(), p.ClubID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]view.TrainerDTO, 0, len(rows))
	for _, t := range rows {
		items = append(items, view.NewTrainerDTO(t))
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.TrainerDTO]{Items: items})
}

type trainerRequest struct {
	Name      string  `json:"name"`
	Title     *string `json:"title"`
	AvatarURL *string `json:"avatar_url"`
}

func (h *Handler) CreateTrainer(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	var req trainerRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("name is required"))
		return
	}
	t, err := h.repo.CreateTrainer(r.Context(), p.ClubID, req.Name, req.Title, req.AvatarURL)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, view.NewTrainerDTO(t))
}

type trainerPatch struct {
	Name      *string `json:"name"`
	Title     *string `json:"title"`
	AvatarURL *string `json:"avatar_url"`
}

func (h *Handler) UpdateTrainer(w http.ResponseWriter, r *http.Request) {
	t, ok := h.loadOwnedTrainer(w, r)
	if !ok {
		return
	}
	var req trainerPatch
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	updated, err := h.repo.UpdateTrainer(r.Context(), t.ID,
		TrainerUpdate{Name: req.Name, Title: req.Title, AvatarURL: req.AvatarURL})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrValidation("name cannot be empty"))
			return
		}
		writeErr(w, r, err, "trainer not found")
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewTrainerDTO(updated))
}

func (h *Handler) DeleteTrainer(w http.ResponseWriter, r *http.Request) {
	t, ok := h.loadOwnedTrainer(w, r)
	if !ok {
		return
	}
	if err := h.repo.DeleteTrainer(r.Context(), t.ID); err != nil {
		writeErr(w, r, err, "trainer not found")
		return
	}
	httpx.JSON(w, r, http.StatusNoContent, nil)
}

// loadOwnedTrainer fetches the trainer in the URL and enforces club ownership.
// A trainer from another club reads as missing rather than forbidden.
func (h *Handler) loadOwnedTrainer(w http.ResponseWriter, r *http.Request) (*domain.Trainer, bool) {
	p := auth.MustPrincipal(r.Context())
	t, err := h.repo.GetTrainer(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, r, err, "trainer not found")
		return nil, false
	}
	if t.ClubID != p.ClubID && !p.IsAdmin() {
		httpx.WriteError(w, r, httpx.ErrNotFound("trainer not found"))
		return nil, false
	}
	return t, true
}

// ---- admin ------------------------------------------------------------------

type adminClubDTO struct {
	view.ClubDTO
	OwnerName      string `json:"owner_name"`
	OwnerEmail     string `json:"owner_email"`
	StudentCount   int    `json:"student_count"`
	ActiveStudents int    `json:"active_students"`
	CodesIssued    int    `json:"codes_issued"`
	CreditBalance  int    `json:"credit_balance"`
	VideoCount     int    `json:"video_count"`
}

func (h *Handler) AdminListClubs(w http.ResponseWriter, r *http.Request) {
	limit := httpx.LimitParam(r, 20, 100)
	var status domain.Status
	if s := r.URL.Query().Get("status"); s != "" {
		status = domain.Status(s)
		if !status.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid status filter"))
			return
		}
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
	rows, err := h.repo.ListClubs(r.Context(), status, ct, cur.ID, limit+1)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]adminClubDTO, 0, limit)
	var next *string
	for idx, s := range rows {
		if idx == limit {
			c := httpx.Cursor{CreatedAt: rows[idx-1].Club.CreatedAt, ID: rows[idx-1].Club.ID}.Encode()
			next = &c
			break
		}
		items = append(items, adminClubDTO{
			ClubDTO:        view.NewClubDTO(s.Club),
			OwnerName:      s.OwnerName,
			OwnerEmail:     s.OwnerEmail,
			StudentCount:   s.StudentCount,
			ActiveStudents: s.ActiveStudents,
			CodesIssued:    s.CodesIssued,
			CreditBalance:  s.CreditBalance,
			VideoCount:     s.VideoCount,
		})
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[adminClubDTO]{Items: items, NextCursor: next})
}

func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, domain.StatusActive)
}

func (h *Handler) Suspend(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, domain.StatusSuspended)
}

func (h *Handler) transition(w http.ResponseWriter, r *http.Request, status domain.Status) {
	c, err := h.repo.SetClubStatus(r.Context(), chi.URLParam(r, "id"), status)
	if err != nil {
		writeErr(w, r, err, "club not found")
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewClubDTO(c))
}

// AdminUpdateClub lets DARF staff correct a club's details or move it between
// plans (for example after an offline contract change).
func (h *Handler) AdminUpdateClub(w http.ResponseWriter, r *http.Request) {
	var req clubPatch
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	up := ClubUpdate{Name: req.Name, City: req.City, LogoURL: req.LogoURL,
		PrimaryColor: req.PrimaryColor, SecondaryColor: req.SecondaryColor}
	if req.Plan != nil {
		plan := domain.BillingPlan(*req.Plan)
		if !plan.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("plan must be 'monthly' or 'yearly'"))
			return
		}
		up.Plan = &plan
	}
	c, err := h.repo.UpdateClub(r.Context(), chi.URLParam(r, "id"), up)
	if err != nil {
		writeErr(w, r, err, "club not found")
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewClubDTO(c))
}

func writeErr(w http.ResponseWriter, r *http.Request, err error, notFoundMsg string) {
	if errors.Is(err, domain.ErrNotFound) {
		httpx.WriteError(w, r, httpx.ErrNotFound(notFoundMsg))
		return
	}
	httpx.WriteError(w, r, err)
}
