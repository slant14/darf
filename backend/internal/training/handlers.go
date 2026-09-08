package training

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/darf/portal/internal/auth"
	"github.com/darf/portal/internal/billing"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/media"
	"github.com/darf/portal/internal/view"
)

// UploadLimits mirror the configured constraints for the reference video.
type UploadLimits struct {
	MaxBytes    int64
	AllowedMIME []string
}

// Handler serves special-training requests and the club mailbox.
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

// ---- club-side requests -----------------------------------------------------

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	h.list(w, r, RequestFilter{ClubID: p.ClubID})
}

// AdminList is the experts' queue; ?open=true narrows it to what is waiting.
func (h *Handler) AdminList(w http.ResponseWriter, r *http.Request) {
	h.list(w, r, RequestFilter{
		ClubID: r.URL.Query().Get("club_id"),
		Open:   r.URL.Query().Get("open") == "true",
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, f RequestFilter) {
	limit := httpx.LimitParam(r, 20, 100)
	if s := r.URL.Query().Get("status"); s != "" {
		st := domain.RequestStatus(s)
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
	rows, err := h.repo.ListRequests(r.Context(), f, ct, cur.ID, limit+1)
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
	// The admin queue shows which club is asking.
	ids := make([]string, 0, len(page))
	for _, req := range page {
		ids = append(ids, req.ClubID)
	}
	names, err := h.repo.ClubNames(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]view.RequestDTO, 0, len(page))
	for _, req := range page {
		dto := view.NewRequestDTO(req)
		dto.ClubName = names[req.ClubID]
		items = append(items, dto)
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.RequestDTO]{Items: items, NextCursor: next})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	req, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewRequestDTO(req))
}

type createRequest struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	SkillLevel  string   `json:"skill_level"`
	Tags        []string `json:"tags"`
	Equipment   *string  `json:"equipment"`
	Athletes    *int     `json:"athletes"`
}

// Create drafts a request. The club then uploads the reference video showing
// how the exercise is done and submits it for the experts to price.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	var req createRequest
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("title is required"))
		return
	}
	if strings.TrimSpace(req.Description) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("description is required"))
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
	if req.Athletes != nil && *req.Athletes < 0 {
		httpx.WriteError(w, r, httpx.ErrValidation("athletes must be non-negative"))
		return
	}
	created, err := h.repo.Create(r.Context(), NewRequest{
		ClubID: p.ClubID, CreatedBy: p.ID, Title: req.Title, Description: req.Description,
		SkillLevel: level, Tags: req.Tags, Equipment: req.Equipment, Athletes: req.Athletes,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, view.NewRequestDTO(created))
}

type updateRequest struct {
	Title       *string   `json:"title"`
	Description *string   `json:"description"`
	SkillLevel  *string   `json:"skill_level"`
	Tags        *[]string `json:"tags"`
	Equipment   *string   `json:"equipment"`
	Athletes    *int      `json:"athletes"`
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	req, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	if req.Status != domain.RequestDraft {
		httpx.WriteError(w, r, httpx.ErrConflict("a submitted request can no longer be edited"))
		return
	}
	var body updateRequest
	if err := httpx.DecodeJSON(w, r, &body, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	up := RequestUpdate{Title: body.Title, Description: body.Description,
		Tags: body.Tags, Equipment: body.Equipment, Athletes: body.Athletes}
	if body.SkillLevel != nil {
		l := domain.SkillLevel(*body.SkillLevel)
		if !l.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid skill_level"))
			return
		}
		up.SkillLevel = &l
	}
	if body.Tags != nil {
		if err := domain.ValidateTags(*body.Tags); err != nil {
			httpx.WriteError(w, r, httpx.ErrValidation(err.Error()))
			return
		}
	}
	updated, err := h.repo.Update(r.Context(), req.ID, up)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrValidation("title and description cannot be empty"))
			return
		}
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewRequestDTO(updated))
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	req, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	if req.Status != domain.RequestDraft {
		httpx.WriteError(w, r, httpx.ErrConflict("only a draft can be deleted"))
		return
	}
	if req.StorageKey != nil {
		_ = h.storage.Delete(r.Context(), *req.StorageKey)
	}
	if err := h.repo.Delete(r.Context(), req.ID); err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusNoContent, nil)
}

// Submit hands the request to the DARF experts and drops a confirmation in the
// club's mailbox so the whole conversation lives in one thread.
func (h *Handler) Submit(w http.ResponseWriter, r *http.Request) {
	req, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	if req.MediaStatus != domain.VideoReady {
		httpx.WriteError(w, r, httpx.ErrConflict("upload the reference video before submitting"))
		return
	}
	submitted, err := h.repo.SetStatus(r.Context(), req.ID, domain.RequestSubmitted, domain.RequestDraft)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrConflict("this request has already been submitted"))
			return
		}
		writeErr(w, r, err)
		return
	}
	id := submitted.ID
	if _, err := h.repo.CreateMessage(r.Context(), NewMessage{
		ClubID:    submitted.ClubID,
		RequestID: &id,
		Sender:    domain.SenderPlatform,
		Subject:   "Request received: " + submitted.Title,
		Body: "Thank you — our experts are reviewing your exercise. " +
			"You will get the implementation price in this mailbox.",
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewRequestDTO(submitted))
}

// Accept / Decline are the club's answer to a quote.
func (h *Handler) Accept(w http.ResponseWriter, r *http.Request) {
	h.answerQuote(w, r, domain.RequestAccepted, "Quote accepted")
}

func (h *Handler) Decline(w http.ResponseWriter, r *http.Request) {
	h.answerQuote(w, r, domain.RequestDeclined, "Quote declined")
}

func (h *Handler) answerQuote(w http.ResponseWriter, r *http.Request, to domain.RequestStatus, subject string) {
	req, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	updated, err := h.repo.SetStatus(r.Context(), req.ID, to, domain.RequestQuoted)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrConflict("this request has no open quote"))
			return
		}
		writeErr(w, r, err)
		return
	}
	p := auth.MustPrincipal(r.Context())
	id := updated.ID
	if _, err := h.repo.CreateMessage(r.Context(), NewMessage{
		ClubID: updated.ClubID, RequestID: &id, Sender: domain.SenderClub, AuthorID: p.ID,
		Subject: subject + ": " + updated.Title,
		Body:    subject + " for “" + updated.Title + "”.",
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewRequestDTO(updated))
}

// ---- reference video upload -------------------------------------------------

type uploadURLRequest struct {
	ContentType string `json:"content_type"`
}

func (h *Handler) UploadURL(w http.ResponseWriter, r *http.Request) {
	req, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	var body uploadURLRequest
	if err := httpx.DecodeJSON(w, r, &body, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ct := strings.ToLower(strings.TrimSpace(body.ContentType))
	ext, known := mimeExt[ct]
	if !known || !allowed(ct, h.limits.AllowedMIME) {
		httpx.WriteError(w, r, httpx.ErrValidation("content_type must be one of: "+strings.Join(h.limits.AllowedMIME, ", ")))
		return
	}
	key := media.KeyForRequestMaster(req.ID, ext)
	url, err := h.storage.PresignPut(r.Context(), key, ct)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrInternal())
		return
	}
	if err := h.repo.AttachUpload(r.Context(), req.ID, key); err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"upload_url":  url,
		"method":      http.MethodPut,
		"headers":     map[string]string{"Content-Type": ct},
		"storage_key": key,
		"expires_in":  900,
	})
}

func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	req, ok := h.loadOwned(w, r)
	if !ok {
		return
	}
	if req.StorageKey == nil {
		httpx.WriteError(w, r, httpx.ErrConflict("no upload to finalize; request an upload URL first"))
		return
	}
	size, _, err := h.storage.Head(r.Context(), *req.StorageKey)
	if err != nil {
		httpx.WriteError(w, r, httpx.ErrConflict("uploaded file not found in storage"))
		return
	}
	if h.limits.MaxBytes > 0 && size > h.limits.MaxBytes {
		httpx.WriteError(w, r, httpx.ErrValidation("uploaded file exceeds the size limit"))
		return
	}
	if err := h.repo.BeginProcessing(r.Context(), req.ID); err != nil {
		writeErr(w, r, err)
		return
	}
	h.worker.Enqueue(req.ID)
	updated, err := h.repo.GetByID(r.Context(), req.ID)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusAccepted, view.NewRequestDTO(updated))
}

// ---- expert review (admin) --------------------------------------------------

func (h *Handler) AdminGet(w http.ResponseWriter, r *http.Request) {
	req, err := h.repo.GetByID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	names, err := h.repo.ClubNames(r.Context(), []string{req.ClubID})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	dto := view.NewRequestDTO(req)
	dto.ClubName = names[req.ClubID]
	httpx.JSON(w, r, http.StatusOK, dto)
}

// StartReview marks a request as being looked at, so two experts do not pick up
// the same one.
func (h *Handler) StartReview(w http.ResponseWriter, r *http.Request) {
	req, err := h.repo.SetStatus(r.Context(), chi.URLParam(r, "id"),
		domain.RequestInReview, domain.RequestSubmitted)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrConflict("only a submitted request can be taken into review"))
			return
		}
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewRequestDTO(req))
}

type quoteRequest struct {
	Complexity string `json:"complexity"`
	PriceCents int    `json:"price_cents"`
	Notes      string `json:"notes"`
}

// Quote prices the implementation and delivers the answer to the club's
// mailbox, which is where the club expects to hear back.
func (h *Handler) Quote(w http.ResponseWriter, r *http.Request) {
	var body quoteRequest
	if err := httpx.DecodeJSON(w, r, &body, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	complexity := domain.Complexity(body.Complexity)
	if !complexity.Valid() {
		httpx.WriteError(w, r, httpx.ErrValidation("complexity must be 'standard', 'advanced' or 'expert'"))
		return
	}
	if body.PriceCents < 0 {
		httpx.WriteError(w, r, httpx.ErrValidation("price_cents must be non-negative"))
		return
	}
	p := auth.MustPrincipal(r.Context())
	req, err := h.repo.SaveQuote(r.Context(), chi.URLParam(r, "id"), Quote{
		Complexity: complexity, PriceCents: body.PriceCents,
		Notes: body.Notes, ReviewedBy: p.ID,
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrConflict("this request is not awaiting a quote"))
			return
		}
		writeErr(w, r, err)
		return
	}

	id := req.ID
	body.Notes = strings.TrimSpace(body.Notes)
	message := fmt.Sprintf(
		"Our experts reviewed “%s”.\n\nTechnical complexity: %s\nImplementation price: $%s\n",
		req.Title, complexity, billing.FormatCents(body.PriceCents))
	if body.Notes != "" {
		message += "\n" + body.Notes + "\n"
	}
	message += "\nAccept the quote in the request page and we will start building the exercise."
	if _, err := h.repo.CreateMessage(r.Context(), NewMessage{
		ClubID: req.ClubID, RequestID: &id, Sender: domain.SenderPlatform, AuthorID: p.ID,
		Subject: "Quote for " + req.Title, Body: message,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewRequestDTO(req))
}

// Deliver closes an accepted request once the exercise ships to the app.
func (h *Handler) Deliver(w http.ResponseWriter, r *http.Request) {
	req, err := h.repo.SetStatus(r.Context(), chi.URLParam(r, "id"),
		domain.RequestDelivered, domain.RequestAccepted)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			httpx.WriteError(w, r, httpx.ErrConflict("only an accepted request can be delivered"))
			return
		}
		writeErr(w, r, err)
		return
	}
	p := auth.MustPrincipal(r.Context())
	id := req.ID
	if _, err := h.repo.CreateMessage(r.Context(), NewMessage{
		ClubID: req.ClubID, RequestID: &id, Sender: domain.SenderPlatform, AuthorID: p.ID,
		Subject: "Delivered: " + req.Title,
		Body:    "“" + req.Title + "” is live for your students in the app.",
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewRequestDTO(req))
}

// ---- mailbox ----------------------------------------------------------------

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	limit := httpx.LimitParam(r, 20, 100)
	cur, hasCur, err := httpx.DecodeCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var ct *time.Time
	if hasCur {
		ct = &cur.CreatedAt
	}
	rows, err := h.repo.ListMessages(r.Context(), p.ClubID,
		r.URL.Query().Get("unread") == "true", r.URL.Query().Get("request_id"),
		ct, cur.ID, limit+1)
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
	for _, m := range page {
		if m.AuthorID != nil {
			ids = append(ids, *m.AuthorID)
		}
	}
	names, err := h.repo.AuthorNames(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]view.MessageDTO, 0, len(page))
	for _, m := range page {
		items = append(items, view.NewMessageDTO(m, authorName(names, m)))
	}
	httpx.JSON(w, r, http.StatusOK, view.Page[view.MessageDTO]{Items: items, NextCursor: next})
}

func authorName(names map[string]string, m *domain.Message) *string {
	if m.AuthorID == nil {
		return nil
	}
	if n, ok := names[*m.AuthorID]; ok {
		return &n
	}
	return nil
}

func (h *Handler) UnreadCount(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	n, err := h.repo.UnreadCount(r.Context(), p.ClubID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]int{"unread": n})
}

func (h *Handler) MarkRead(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	m, err := h.repo.MarkRead(r.Context(), p.ClubID, chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, view.NewMessageDTO(m, nil))
}

type replyRequest struct {
	RequestID *string `json:"request_id"`
	Subject   string  `json:"subject"`
	Body      string  `json:"body"`
}

// Reply lets the club write back to DARF inside the same thread.
func (h *Handler) Reply(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	var body replyRequest
	if err := httpx.DecodeJSON(w, r, &body, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if strings.TrimSpace(body.Subject) == "" || strings.TrimSpace(body.Body) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("subject and body are required"))
		return
	}
	if body.RequestID != nil {
		req, err := h.repo.GetByID(r.Context(), *body.RequestID)
		if err != nil || req.ClubID != p.ClubID {
			httpx.WriteError(w, r, httpx.ErrValidation("unknown request"))
			return
		}
	}
	m, err := h.repo.CreateMessage(r.Context(), NewMessage{
		ClubID: p.ClubID, RequestID: body.RequestID, Sender: domain.SenderClub,
		AuthorID: p.ID, Subject: body.Subject, Body: body.Body,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, view.NewMessageDTO(m, nil))
}

type adminMessageRequest struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// AdminSendMessage posts into a club's mailbox from the platform side.
func (h *Handler) AdminSendMessage(w http.ResponseWriter, r *http.Request) {
	var body adminMessageRequest
	if err := httpx.DecodeJSON(w, r, &body, 0); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if strings.TrimSpace(body.Subject) == "" || strings.TrimSpace(body.Body) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("subject and body are required"))
		return
	}
	p := auth.MustPrincipal(r.Context())
	m, err := h.repo.CreateMessage(r.Context(), NewMessage{
		ClubID: chi.URLParam(r, "id"), Sender: domain.SenderPlatform, AuthorID: p.ID,
		Subject: body.Subject, Body: body.Body,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusCreated, view.NewMessageDTO(m, nil))
}

// loadOwned fetches the request in the URL and enforces club scoping.
func (h *Handler) loadOwned(w http.ResponseWriter, r *http.Request) (*domain.TrainingRequest, bool) {
	p := auth.MustPrincipal(r.Context())
	req, err := h.repo.GetByID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, r, err)
		return nil, false
	}
	if req.ClubID != p.ClubID && !p.IsAdmin() {
		httpx.WriteError(w, r, httpx.ErrNotFound("request not found"))
		return nil, false
	}
	return req, true
}

func allowed(ct string, list []string) bool {
	for _, a := range list {
		if strings.EqualFold(a, ct) {
			return true
		}
	}
	return false
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		httpx.WriteError(w, r, httpx.ErrNotFound("not found"))
		return
	}
	httpx.WriteError(w, r, err)
}
