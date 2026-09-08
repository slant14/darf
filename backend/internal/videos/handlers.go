package videos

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
	"github.com/darf/portal/internal/media"
	"github.com/darf/portal/internal/view"
)

// UploadLimits mirror the configured constraints.
type UploadLimits struct {
	MaxBytes    int64
	MaxDuration int
	AllowedMIME []string
}

// TrainerStore lets the handler validate trainer attribution and hydrate
// trainer names without importing the clubs package's concrete repo.
type TrainerStore interface {
	GetTrainer(ctx context.Context, id string) (*domain.Trainer, error)
	TrainerNames(ctx context.Context, ids []string) (map[string]string, error)
}

// Handler serves club video CRUD and the upload lifecycle.
type Handler struct {
	repo     *Repo
	trainers TrainerStore
	storage  *media.Storage
	worker   *media.Worker
	limits   UploadLimits
}

func NewHandler(repo *Repo, trainers TrainerStore, storage *media.Storage, worker *media.Worker, limits UploadLimits) *Handler {
	return &Handler{repo: repo, trainers: trainers, storage: storage, worker: worker, limits: limits}
}

var mimeExt = map[string]string{
	"video/mp4":       ".mp4",
	"video/quicktime": ".mov",
	"video/webm":      ".webm",
}

// ---- List / detail ----------------------------------------------------------

// ListMine lists the club's own uploads. ?include_general=true adds the DARF
// library, which is how a club browses everything its students can see.
func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	f := ListFilter{
		ClubID:         p.ClubID,
		IncludeGeneral: r.URL.Query().Get("include_general") == "true",
		TrainerID:      r.URL.Query().Get("trainer_id"),
	}
	h.list(w, r, f)
}

// AdminList lists every club's videos, or just the DARF library with
// ?general=true.
func (h *Handler) AdminList(w http.ResponseWriter, r *http.Request) {
	f := ListFilter{
		ClubID:      r.URL.Query().Get("club_id"),
		GeneralOnly: r.URL.Query().Get("general") == "true",
	}
	h.list(w, r, f)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, f ListFilter) {
	limit := httpx.LimitParam(r, 20, 100)
	f.Search = r.URL.Query().Get("search")
	if v := r.URL.Query().Get("status"); v != "" {
		st := domain.VideoStatus(v)
		if !st.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid status filter"))
			return
		}
		f.Status = st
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

	page := rows
	var next *string
	if len(rows) > limit {
		c := httpx.Cursor{CreatedAt: rows[limit-1].CreatedAt, ID: rows[limit-1].ID}.Encode()
		next = &c
		page = rows[:limit]
	}
	items, err := h.hydrate(r.Context(), page)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.VideoDTO]{Items: items, NextCursor: next})
}

// hydrate attaches trainer names to a page of videos in one extra query.
func (h *Handler) hydrate(ctx context.Context, rows []*domain.Video) ([]view.VideoDTO, error) {
	ids := make([]string, 0, len(rows))
	for _, v := range rows {
		if v.TrainerID != nil {
			ids = append(ids, *v.TrainerID)
		}
	}
	names, err := h.trainers.TrainerNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]view.VideoDTO, 0, len(rows))
	for _, v := range rows {
		out = append(out, view.NewVideoDTO(v, trainerName(names, v.TrainerID)))
	}
	return out, nil
}

func trainerName(names map[string]string, id *string) *string {
	if id == nil {
		return nil
	}
	if n, ok := names[*id]; ok {
		return &n
	}
	return nil
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	v, err := h.loadOwned(w, r)
	if err != nil {
		return
	}
	h.writeVideo(w, r, http.StatusOK, v)
}

func (h *Handler) writeVideo(w http.ResponseWriter, r *http.Request, status int, v *domain.Video) {
	items, err := h.hydrate(r.Context(), []*domain.Video{v})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, status, items[0])
}

// ---- Moderation -------------------------------------------------------------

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
		h.writeVideo(w, r, http.StatusOK, v)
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
		h.writeVideo(w, r, http.StatusOK, v)
	default:
		httpx.WriteError(w, r, httpx.ErrValidation("decision must be 'approve' or 'reject'"))
	}
}

// ---- Create / update --------------------------------------------------------

type createRequest struct {
	TrainerID     *string  `json:"trainer_id"`
	TitleRU       string   `json:"title_ru"`
	TitleEN       *string  `json:"title_en"`
	DescriptionRU *string  `json:"description_ru"`
	DescriptionEN *string  `json:"description_en"`
	SkillLevel    string   `json:"skill_level"`
	Tags          []string `json:"tags"`
	Points        int      `json:"points"`
	// General marks a DARF library video; admins only.
	General bool `json:"general"`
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

	n := NewVideo{
		TitleRU: req.TitleRU, TitleEN: req.TitleEN,
		DescriptionRU: req.DescriptionRU, DescriptionEN: req.DescriptionEN,
		SkillLevel: level, Tags: req.Tags, Points: req.Points,
	}
	switch {
	case req.General:
		if !p.IsAdmin() {
			httpx.WriteError(w, r, httpx.ErrForbidden("only DARF staff publish general trainings"))
			return
		}
	case p.ClubID != "":
		club := p.ClubID
		n.ClubID = &club
	default:
		httpx.WriteError(w, r, httpx.ErrValidation("set general=true to add a DARF library training"))
		return
	}
	if req.TrainerID != nil {
		if !h.trainerBelongs(w, r, *req.TrainerID) {
			return
		}
		n.TrainerID = req.TrainerID
	}

	v, err := h.repo.Create(r.Context(), n)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeVideo(w, r, http.StatusCreated, v)
}

type updateRequest struct {
	TrainerID     *string   `json:"trainer_id"`
	TitleRU       *string   `json:"title_ru"`
	TitleEN       *string   `json:"title_en"`
	DescriptionRU *string   `json:"description_ru"`
	DescriptionEN *string   `json:"description_en"`
	SkillLevel    *string   `json:"skill_level"`
	Tags          *[]string `json:"tags"`
	Points        *int      `json:"points"`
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
		Tags: req.Tags, Points: req.Points,
	}
	if req.TitleRU != nil && strings.TrimSpace(*req.TitleRU) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("title_ru cannot be empty"))
		return
	}
	if req.TrainerID != nil {
		if strings.TrimSpace(*req.TrainerID) == "" {
			up.ClearTrainer = true
		} else {
			if !h.trainerBelongs(w, r, *req.TrainerID) {
				return
			}
			up.TrainerID = req.TrainerID
		}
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
	h.writeVideo(w, r, http.StatusOK, updated)
}

// trainerBelongs rejects attributing a video to another club's trainer.
func (h *Handler) trainerBelongs(w http.ResponseWriter, r *http.Request, trainerID string) bool {
	p := auth.MustPrincipal(r.Context())
	t, err := h.trainers.GetTrainer(r.Context(), trainerID)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrValidation("unknown trainer"))
		return false
	}
	if t.ClubID != p.ClubID && !p.IsAdmin() {
		httpx.WriteError(w, r, httpx.ErrValidation("unknown trainer"))
		return false
	}
	return true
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
	updated, err := h.repo.GetByID(r.Context(), v.ID)
	if err != nil {
		writeRepoErr(w, r, err)
		return
	}
	h.writeVideo(w, r, http.StatusAccepted, updated)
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
	h.writeVideo(w, r, http.StatusOK, published)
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
	h.writeVideo(w, r, http.StatusOK, archived)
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

// loadOwned fetches the video from the URL and enforces club ownership (admins
// pass, and may also edit the general library). Non-owners get 404 so the API
// never confirms that another club's video exists.
func (h *Handler) loadOwned(w http.ResponseWriter, r *http.Request) (*domain.Video, error) {
	id := chi.URLParam(r, "id")
	v, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		writeRepoErr(w, r, err)
		return nil, err
	}
	p := auth.MustPrincipal(r.Context())
	owned := v.ClubID != nil && *v.ClubID == p.ClubID
	if !owned && !p.IsAdmin() {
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
