// Package app implements the mobile-facing contract (§6): a read-only content
// feed and coach profiles, plus the analytics events ingestion sink. It is
// authenticated with a static app API key; the Flutter app is NOT wired here.
package app

import (
	"crypto/subtle"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/darf/portal/internal/analytics"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/instructors"
	"github.com/darf/portal/internal/videos"
)

// Handler serves the mobile contract endpoints.
type Handler struct {
	videos       *videos.Repo
	instructors  *instructors.Repo
	analytics    *analytics.Service
	appKey       string
	maxBatchSize int
}

func NewHandler(v *videos.Repo, i *instructors.Repo, a *analytics.Service, appKey string) *Handler {
	return &Handler{videos: v, instructors: i, analytics: a, appKey: appKey, maxBatchSize: 500}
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

// ---- Content feed -----------------------------------------------------------

func (h *Handler) Content(w http.ResponseWriter, r *http.Request) {
	limit := httpx.LimitParam(r, 20, 100)
	var sport domain.Sport
	if v := r.URL.Query().Get("sport"); v != "" {
		sport = domain.Sport(v)
		if !sport.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid sport"))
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
	rows, err := h.videos.ListPublished(r.Context(), sport, level, ct, cur.ID, limit+1)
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
		ids = append(ids, v.InstructorID)
	}
	insMap, err := h.instructors.ListByIDs(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]cardDTO, 0, len(page))
	for _, v := range page {
		items = append(items, newCardDTO(v, insMap[v.InstructorID]))
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

func (h *Handler) InstructorProfile(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	in, err := h.instructors.GetByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrNotFound("instructor not found"))
		return
	}
	if in.Status != domain.StatusActive {
		httpx.WriteError(w, r, httpx.ErrNotFound("instructor not found"))
		return
	}
	httpx.JSON(w, r, http.StatusOK, newProfileDTO(in))
}
