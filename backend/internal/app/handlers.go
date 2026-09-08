// Package app implements the mobile-facing contract: QR activation, the
// training feed a student sees, and the analytics event sink. It is
// authenticated with a static app API key; the Flutter app is NOT wired here.
package app

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/darf/portal/internal/analytics"
	"github.com/darf/portal/internal/codes"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/students"
	"github.com/darf/portal/internal/videos"
)

// TrainerStore hydrates trainer names on club trainings.
type TrainerStore interface {
	TrainerNames(ctx context.Context, ids []string) (map[string]string, error)
}

// Handler serves the mobile contract endpoints.
type Handler struct {
	videos       *videos.Repo
	students     *students.Repo
	codes        *codes.Service
	trainers     TrainerStore
	analytics    *analytics.Service
	appKey       string
	maxBatchSize int
}

func NewHandler(v *videos.Repo, s *students.Repo, c *codes.Service, t TrainerStore, a *analytics.Service, appKey string) *Handler {
	return &Handler{
		videos: v, students: s, codes: c, trainers: t, analytics: a,
		appKey: appKey, maxBatchSize: 500,
	}
}

// RequireAppKey guards the mobile contract with the static X-DARF-App-Key.
func (h *Handler) RequireAppKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-DARF-App-Key")
		if h.appKey == "" || subtle.ConstantTimeCompare([]byte(key), []byte(h.appKey)) != 1 {
			httpx.WriteError(w, r, httpx.ErrUnauthorized("invalid app key"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---- activation -------------------------------------------------------------

type activateRequest struct {
	Code     string `json:"code"`
	DeviceID string `json:"device_id"`
}

// Activate exchanges a scanned QR code for the student's app identity. The code
// binds to this device: a new phone or SIM means a new code, which the club
// issues from the portal.
func (h *Handler) Activate(w http.ResponseWriter, r *http.Request) {
	var req activateRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.DeviceID) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("code and device_id are required"))
		return
	}
	act, err := h.codes.Activate(r.Context(), req.Code, req.DeviceID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			httpx.WriteError(w, r, httpx.ErrNotFound("unknown activation code"))
		case errors.Is(err, domain.ErrCodeUsed):
			httpx.WriteError(w, r, httpx.ErrConflict("this code is already in use on another device — ask your club for a new one").
				WithDetails(map[string]any{"reason": "device_mismatch"}))
		case errors.Is(err, domain.ErrCodeNotUsable):
			httpx.WriteError(w, r, httpx.ErrConflict("this code is no longer valid — ask your club for a new one").
				WithDetails(map[string]any{"reason": "code_retired"}))
		default:
			httpx.WriteError(w, r, err)
		}
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"app_user_id": act.AppUserID,
		"student":     newStudentDTO(act.Student),
		"club":        newClubDTO(act.Club),
	})
}

// Me returns the signed-in student's profile for the app's header.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	student, ok := h.resolveStudent(w, r, r.URL.Query().Get("app_user_id"))
	if !ok {
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"student": newStudentDTO(student)})
}

// ---- content feed -----------------------------------------------------------

// Content returns the trainings a student may do: the DARF library plus their
// own club's videos. Without an app_user_id only the general library is served.
func (h *Handler) Content(w http.ResponseWriter, r *http.Request) {
	limit := httpx.LimitParam(r, 20, 100)
	clubID := ""
	if appUserID := r.URL.Query().Get("app_user_id"); appUserID != "" {
		student, err := h.students.GetByAppUser(r.Context(), appUserID)
		if err == nil {
			clubID = student.ClubID
		} else if !errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, r, err)
			return
		}
	}
	var level domain.SkillLevel
	if v := r.URL.Query().Get("level"); v != "" {
		level = domain.SkillLevel(v)
		if !level.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid level"))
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
	rows, err := h.videos.ListPublished(r.Context(), clubID, level, ct, cur.ID, limit+1)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var next *string
	page := rows
	if len(rows) > limit {
		last := rows[limit-1]
		if last.PublishedAt != nil {
			c := httpx.Cursor{CreatedAt: *last.PublishedAt, ID: last.ID}.Encode()
			next = &c
		}
		page = rows[:limit]
	}

	ids := make([]string, 0, len(page))
	for _, v := range page {
		if v.TrainerID != nil {
			ids = append(ids, *v.TrainerID)
		}
	}
	names, err := h.trainers.TrainerNames(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]cardDTO, 0, len(page))
	for _, v := range page {
		var name *string
		if v.TrainerID != nil {
			if n, ok := names[*v.TrainerID]; ok {
				name = &n
			}
		}
		items = append(items, newCardDTO(v, name))
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

// resolveStudent looks up the student behind an app user id, writing the error
// response itself when there is none.
func (h *Handler) resolveStudent(w http.ResponseWriter, r *http.Request, appUserID string) (*domain.Student, bool) {
	if strings.TrimSpace(appUserID) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("app_user_id is required"))
		return nil, false
	}
	student, err := h.students.GetByAppUser(r.Context(), appUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, r, httpx.ErrNotFound("this device is not activated"))
			return nil, false
		}
		httpx.WriteError(w, r, err)
		return nil, false
	}
	return student, true
}
