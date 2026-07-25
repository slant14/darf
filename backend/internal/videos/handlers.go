package videos

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/darf/portal/internal/auth"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/media"
	"github.com/darf/portal/internal/view"
)

// UploadLimits mirror the configured constraints.
type UploadLimits struct {
	MaxBytes    int64
	MaxDuration int
	AllowedMIME []string
}

// Handler serves instructor video CRUD and the upload lifecycle.
type Handler struct {
	repo    *Repo
	storage *media.Storage
	worker  *media.Worker
	limits  UploadLimits
}

func NewHandler(repo *Repo, storage *media.Storage, worker *media.Worker, limits UploadLimits) *Handler {
	return &Handler{repo: repo, storage: storage, worker: worker, limits: limits}
}

var mimeExt = map[string]string{
	"video/mp4":       ".mp4",
	"video/quicktime": ".mov",
	"video/webm":      ".webm",
}

// ---- List / detail ----------------------------------------------------------

func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	h.list(w, r, p.ID)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, instructorID string) {
	limit := httpx.LimitParam(r, 20, 100)
	f := ListFilter{InstructorID: instructorID, Search: r.URL.Query().Get("search")}
	if v := r.URL.Query().Get("status"); v != "" {
		st := domain.VideoStatus(v)
		if !st.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid status filter"))
			return
		}
		f.Status = st
	}
	if v := r.URL.Query().Get("sport"); v != "" {
		s := domain.Sport(v)
		if !s.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid sport filter"))
			return
		}
		f.Sport = s
	}
	if v := r.URL.Query().Get("level"); v != "" {
		l := domain.SkillLevel(v)
		if !l.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid level filter"))
			return
		}
		f.SkillLevel = l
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
	items := make([]view.VideoDTO, 0, limit)
	var next *string
	for idx, v := range rows {
		if idx == limit {
			c := httpx.Cursor{CreatedAt: rows[idx-1].CreatedAt, ID: rows[idx-1].ID}.Encode()
			next = &c
			break
		}
		items = append(items, view.NewVideoDTO(v))
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.VideoDTO]{Items: items, NextCursor: next})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	v, err := h.loadOwned(w, r)
	if err != nil {
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewVideoDTO(v))
}

// ---- Admin ------------------------------------------------------------------

// AdminList lists all videos (optionally filtered by ?instructor_id=).
func (h *Handler) AdminList(w http.ResponseWriter, r *http.Request) {
	h.list(w, r, r.URL.Query().Get("instructor_id"))
}

type moderateRequest struct {
	Decision string `json:"decision"` // approve | reject
	Reason   string `json:"reason"`
}

func (h *Handler) Moderate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req moderateRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	switch req.Decision {
	case "approve":
		v, err := h.repo.Moderate(r.Context(), id, true, "")
		if err != nil {
			writeRepoErr(w, r, err)
			return
		}
		httpx.JSON(w, r, http.StatusOK, view.NewVideoDTO(v))
	case "reject":
		if strings.TrimSpace(req.Reason) == "" {
			httpx.WriteError(w, r, httpx.ErrValidation("reason is required to reject"))
			return
		}
		v, err := h.repo.Moderate(r.Context(), id, false, req.Reason)
		if err != nil {
			writeRepoErr(w, r, err)
			return
		}
		httpx.JSON(w, r, http.StatusOK, view.NewVideoDTO(v))
	default:
		httpx.WriteError(w, r, httpx.ErrValidation("decision must be 'approve' or 'reject'"))
	}
}

// ---- Create / update --------------------------------------------------------

type createRequest struct {
	TitleRU       string   `json:"title_ru"`
	TitleEN       *string  `json:"title_en"`
	DescriptionRU *string  `json:"description_ru"`
	DescriptionEN *string  `json:"description_en"`
	Sport         string   `json:"sport"`
	SkillLevel    string   `json:"skill_level"`
	Tags          []string `json:"tags"`
	Points        int      `json:"points"`
	IsFree        bool     `json:"is_free"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	var req createRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if strings.TrimSpace(req.TitleRU) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("title_ru is required"))
		return
	}
	sport := domain.Sport(req.Sport)
	if !sport.Valid() {
		httpx.WriteError(w, r, httpx.ErrValidation("sport must be 'soccer' or 'boxing'"))
		return
	}
	level := domain.SkillLevel(req.SkillLevel)
	if !level.Valid() {
		httpx.WriteError(w, r, httpx.ErrValidation("invalid skill_level"))
		return
	}
	if err := domain.ValidateTags(req.Tags); err != nil {
		httpx.WriteError(w, r, httpx.ErrValidation(err.Error()))
		return
	}
	if req.Points < 0 {
		httpx.WriteError(w, r, httpx.ErrValidation("points must be non-negative"))
		return
	}
	v, err := h.repo.Create(r.Context(), NewVideo{
		InstructorID: p.ID, TitleRU: req.TitleRU, TitleEN: req.TitleEN,
		DescriptionRU: req.DescriptionRU, DescriptionEN: req.DescriptionEN,
		Sport: sport, SkillLevel: level, Tags: req.Tags, Points: req.Points, IsFree: req.IsFree,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, view.NewVideoDTO(v))
}

type updateRequest struct {
	TitleRU       *string   `json:"title_ru"`
	TitleEN       *string   `json:"title_en"`
	DescriptionRU *string   `json:"description_ru"`
	DescriptionEN *string   `json:"description_en"`
	Sport         *string   `json:"sport"`
	SkillLevel    *string   `json:"skill_level"`
	Tags          *[]string `json:"tags"`
	Points        *int      `json:"points"`
	IsFree        *bool     `json:"is_free"`
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	v, err := h.loadOwned(w, r)
	if err != nil {
		return
	}
	var req updateRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	up := VideoUpdate{
		TitleRU: req.TitleRU, TitleEN: req.TitleEN,
		DescriptionRU: req.DescriptionRU, DescriptionEN: req.DescriptionEN,
		Tags: req.Tags, Points: req.Points, IsFree: req.IsFree,
	}
	if req.TitleRU != nil && strings.TrimSpace(*req.TitleRU) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("title_ru cannot be empty"))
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
	if req.SkillLevel != nil {
		l := domain.SkillLevel(*req.SkillLevel)
		if !l.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid skill_level"))
			return
		}
		up.SkillLevel = &l
	}
	if req.Tags != nil {
		if err := domain.ValidateTags(*req.Tags); err != nil {
			httpx.WriteError(w, r, httpx.ErrValidation(err.Error()))
			return
		}
	}
	if req.Points != nil && *req.Points < 0 {
		httpx.WriteError(w, r, httpx.ErrValidation("points must be non-negative"))
		return
	}
	updated, err := h.repo.Update(r.Context(), v.ID, up)
	if err != nil {
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewVideoDTO(updated))
}

// ---- Upload lifecycle -------------------------------------------------------

type uploadURLRequest struct {
	ContentType string `json:"content_type"`
}

type uploadURLResponse struct {
	UploadURL  string            `json:"upload_url"`
	Method     string            `json:"method"`
	Headers    map[string]string `json:"headers"`
	StorageKey string            `json:"storage_key"`
	ExpiresIn  int               `json:"expires_in"`
}

func (h *Handler) UploadURL(w http.ResponseWriter, r *http.Request) {
	v, err := h.loadOwned(w, r)
	if err != nil {
		return
	}
	var req uploadURLRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ct := strings.ToLower(strings.TrimSpace(req.ContentType))
	ext, ok := mimeExt[ct]
	if !ok || !allowed(ct, h.limits.AllowedMIME) {
		httpx.WriteError(w, r, httpx.ErrValidation("content_type must be one of: "+strings.Join(h.limits.AllowedMIME, ", ")))
		return
	}
	key := media.KeyForMaster(v.ID, ext)
	url, err := h.storage.PresignPut(r.Context(), key, ct)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrInternal())
		return
	}
	if err := h.repo.AttachUpload(r.Context(), v.ID, key); err != nil {
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, uploadURLResponse{
		UploadURL:  url,
		Method:     http.MethodPut,
		Headers:    map[string]string{"Content-Type": ct},
		StorageKey: key,
		ExpiresIn:  900,
	})
}

func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	v, err := h.loadOwned(w, r)
	if err != nil {
		return
	}
	if v.StorageKey == nil {
		httpx.WriteError(w, r, httpx.ErrConflict("no upload to finalize; request an upload URL first"))
		return
	}
	size, _, err := h.storage.Head(r.Context(), *v.StorageKey)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrConflict("uploaded file not found in storage"))
		return
	}
	if h.limits.MaxBytes > 0 && size > h.limits.MaxBytes {
		httpx.WriteError(w, r, httpx.ErrValidation("uploaded file exceeds the size limit"))
		return
	}
	if err := h.repo.BeginProcessing(r.Context(), v.ID); err != nil {
		writeRepoErr(w, r, err)
		return
	}
	h.worker.Enqueue(v.ID)
	updated, _ := h.repo.GetByID(r.Context(), v.ID)
	httpx.JSON(w, r, http.StatusAccepted, view.NewVideoDTO(updated))
}

type thumbnailURLResponse struct {
	UploadURL    string            `json:"upload_url"`
	Method       string            `json:"method"`
	Headers      map[string]string `json:"headers"`
	ThumbnailURL string            `json:"thumbnail_url"`
	ExpiresIn    int               `json:"expires_in"`
}

func (h *Handler) ThumbnailURL(w http.ResponseWriter, r *http.Request) {
	v, err := h.loadOwned(w, r)
	if err != nil {
		return
	}
	key := media.KeyForThumbnail(v.ID)
	url, err := h.storage.PresignPut(r.Context(), key, "image/jpeg")
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrInternal())
		return
	}
	publicURL := h.storage.PublicURL(key)
	if _, err := h.repo.SetThumbnail(r.Context(), v.ID, publicURL); err != nil {
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, thumbnailURLResponse{
		UploadURL:    url,
		Method:       http.MethodPut,
		Headers:      map[string]string{"Content-Type": "image/jpeg"},
		ThumbnailURL: publicURL,
		ExpiresIn:    900,
	})
}

func (h *Handler) Publish(w http.ResponseWriter, r *http.Request) {
	v, err := h.loadOwned(w, r)
	if err != nil {
		return
	}
	published, err := h.repo.Publish(r.Context(), v.ID)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrConflict("video must be in 'ready' state to publish"))
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewVideoDTO(published))
}

func (h *Handler) Archive(w http.ResponseWriter, r *http.Request) {
	v, err := h.loadOwned(w, r)
	if err != nil {
		return
	}
	archived, err := h.repo.Archive(r.Context(), v.ID)
	if err != nil {
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewVideoDTO(archived))
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	v, err := h.loadOwned(w, r)
	if err != nil {
		return
	}
	if v.StorageKey != nil {
		_ = h.storage.Delete(r.Context(), *v.StorageKey)
	}
	_ = h.storage.Delete(r.Context(), media.KeyForThumbnail(v.ID))
	if err := h.repo.Delete(r.Context(), v.ID); err != nil {
		writeRepoErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusNoContent, nil)
}

// loadOwned fetches the video from the URL and enforces ownership (admins pass).
// Non-owners get 404 to avoid leaking existence.
func (h *Handler) loadOwned(w http.ResponseWriter, r *http.Request) (*domain.Video, error) {
	id := chi.URLParam(r, "id")
	v, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		writeRepoErr(w, r, err)
		return nil, err
	}
	p := auth.MustPrincipal(r.Context())
	if v.InstructorID != p.ID && !p.IsAdmin() {
		err := httpx.ErrNotFound("video not found")
		httpx.WriteError(w, r, err)
		return nil, err
	}
	return v, nil
}

func allowed(ct string, list []string) bool {
	for _, a := range list {
		if strings.EqualFold(a, ct) {
			return true
		}
	}
	return false
}

func writeRepoErr(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		httpx.WriteError(w, r, httpx.ErrNotFound("video not found"))
		return
	}
	httpx.WriteError(w, r, err)
}
