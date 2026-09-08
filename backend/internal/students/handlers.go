package students

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/darf/portal/internal/auth"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/view"
)

// CodeStore is the slice of the codes service the roster needs: it shows each
// student's live code and can issue one the moment a student is added.
type CodeStore interface {
	LiveCodesFor(ctx context.Context, studentIDs []string) (map[string]*domain.ActivationCode, error)
	Issue(ctx context.Context, club *domain.Club, studentID string, reason domain.CodeReason) (*domain.ActivationCode, error)
	Payload(code string) string
}

// ClubStore loads the caller's club (needed to spend a credit when issuing).
type ClubStore interface {
	GetClub(ctx context.Context, id string) (*domain.Club, error)
}

// Handler serves the club roster.
type Handler struct {
	repo  *Repo
	codes CodeStore
	clubs ClubStore
}

func NewHandler(repo *Repo, codes CodeStore, clubs ClubStore) *Handler {
	return &Handler{repo: repo, codes: codes, clubs: clubs}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	limit := httpx.LimitParam(r, 20, 100)
	f := ListFilter{
		ClubID: p.ClubID,
		Squad:  r.URL.Query().Get("squad"),
		Search: r.URL.Query().Get("search"),
	}
	if s := r.URL.Query().Get("status"); s != "" {
		st := domain.StudentStatus(s)
		if !st.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid status filter"))
			return
		}
		f.Status = st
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

	page := rows
	var next *string
	if len(rows) > limit {
		c := httpx.Cursor{CreatedAt: rows[limit-1].CreatedAt, ID: rows[limit-1].ID}.Encode()
		next = &c
		page = rows[:limit]
	}

	ids := make([]string, 0, len(page))
	for _, s := range page {
		ids = append(ids, s.ID)
	}
	codes, err := h.codes.LiveCodesFor(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]view.StudentDTO, 0, len(page))
	for _, s := range page {
		items = append(items, h.studentDTO(s, codes[s.ID]))
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.StudentDTO]{Items: items, NextCursor: next})
}

func (h *Handler) studentDTO(s *domain.Student, code *domain.ActivationCode) view.StudentDTO {
	dto := view.NewStudentDTO(s)
	if code != nil {
		c := view.NewCodeDTO(code, h.codes.Payload(code.Code))
		c.StudentName = s.Name
		dto.Code = &c
	}
	return dto
}

// Filters feeds the roster's filter controls and headline counts.
func (h *Handler) Filters(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	squads, err := h.repo.Squads(r.Context(), p.ClubID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	counts, err := h.repo.Counts(r.Context(), p.ClubID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"squads": squads, "counts": counts})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	s, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	codes, err := h.codes.LiveCodesFor(r.Context(), []string{s.ID})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, h.studentDTO(s, codes[s.ID]))
}

type createRequest struct {
	Name  string  `json:"name"`
	Squad *string `json:"squad"`
	// IssueCode asks for an activation code straight away, which is the normal
	// path: a student is registered in order to be given their QR.
	IssueCode bool `json:"issue_code"`
}

// Create registers a student. A name is the only thing we ask for — no birth
// date, contact details or guardian data — so the club can add a whole squad in
// a minute without collecting anything sensitive.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	var req createRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("name is required"))
		return
	}
	student, err := h.repo.Create(r.Context(), p.ClubID, req.Name, trimmed(req.Squad))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var code *domain.ActivationCode
	if req.IssueCode {
		club, err := h.clubs.GetClub(r.Context(), p.ClubID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		code, err = h.codes.Issue(r.Context(), club, student.ID, domain.ReasonInitial)
		if err != nil {
			// The student is kept: the club can order codes and issue one later,
			// which is friendlier than losing the roster entry over a quota.
			if errors.Is(err, domain.ErrNoCredits) {
				httpx.JSON(w, r, http.StatusCreated, map[string]any{
					"student": h.studentDTO(student, nil),
					"warning": "no_credits",
				})
				return
			}
			httpx.WriteError(w, r, err)
			return
		}
	}
	httpx.JSON(w, r, http.StatusCreated, h.studentDTO(student, code))
}

type updateRequest struct {
	Name   *string `json:"name"`
	Squad  *string `json:"squad"`
	Status *string `json:"status"`
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	s, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	var req updateRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	up := Update{Name: req.Name, Squad: req.Squad}
	if req.Status != nil {
		st := domain.StudentStatus(*req.Status)
		if !st.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("status must be 'invited', 'active' or 'inactive'"))
			return
		}
		up.Status = &st
	}
	updated, err := h.repo.Update(r.Context(), s.ID, up)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrValidation("name cannot be empty"))
			return
		}
		writeErr(w, r, err)
		return
	}
	codes, err := h.codes.LiveCodesFor(r.Context(), []string{updated.ID})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, h.studentDTO(updated, codes[updated.ID]))
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	s, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	if err := h.repo.Delete(r.Context(), s.ID); err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusNoContent, nil)
}

// loadOwned fetches the student in the URL and enforces club scoping. A student
// of another club reads as missing rather than forbidden.
func (h *Handler) loadOwned(w http.ResponseWriter, r *http.Request) (*domain.Student, bool) {
	p := auth.MustPrincipal(r.Context())
	s, err := h.repo.GetByID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, r, err)
		return nil, false
	}
	if s.ClubID != p.ClubID && !p.IsAdmin() {
		httpx.WriteError(w, r, httpx.ErrNotFound("student not found"))
		return nil, false
	}
	return s, true
}

func trimmed(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		httpx.WriteError(w, r, httpx.ErrNotFound("student not found"))
		return
	}
	httpx.WriteError(w, r, err)
}
