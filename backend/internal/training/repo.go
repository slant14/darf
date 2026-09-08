// Package training owns special-training requests — a club asking DARF to build
// a custom exercise for its students — and the club mailbox those requests are
// answered in. It implements media.ProcessingStore for the reference video a
// club records with its request.
package training

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/darf/portal/internal/domain"
)

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

const requestCols = `id, club_id, created_by, title, description, skill_level, tags,
	equipment, athletes, storage_key, playback_url, thumbnail_url, duration_seconds,
	media_status, status, complexity, quoted_price_cents, expert_notes, reviewed_by,
	reviewed_at, created_at, updated_at`

const messageCols = `id, club_id, request_id, sender, author_id, subject, body, read_at, created_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanRequest(row scanner) (*domain.TrainingRequest, error) {
	var r domain.TrainingRequest
	var level, mediaStatus, status string
	var complexity *string
	err := row.Scan(&r.ID, &r.ClubID, &r.CreatedBy, &r.Title, &r.Description, &level, &r.Tags,
		&r.Equipment, &r.Athletes, &r.StorageKey, &r.PlaybackURL, &r.ThumbnailURL,
		&r.DurationSeconds, &mediaStatus, &status, &complexity, &r.QuotedPriceCents,
		&r.ExpertNotes, &r.ReviewedBy, &r.ReviewedAt, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	r.SkillLevel = domain.SkillLevel(level)
	r.MediaStatus = domain.VideoStatus(mediaStatus)
	r.Status = domain.RequestStatus(status)
	if complexity != nil {
		c := domain.Complexity(*complexity)
		r.Complexity = &c
	}
	return &r, nil
}

func scanMessage(row scanner) (*domain.Message, error) {
	var m domain.Message
	var sender string
	err := row.Scan(&m.ID, &m.ClubID, &m.RequestID, &sender, &m.AuthorID, &m.Subject,
		&m.Body, &m.ReadAt, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	m.Sender = domain.MessageSender(sender)
	return &m, nil
}

// ---- requests ---------------------------------------------------------------

// NewRequest carries the insertable fields of a request draft.
type NewRequest struct {
	ClubID      string
	CreatedBy   string
	Title       string
	Description string
	SkillLevel  domain.SkillLevel
	Tags        []string
	Equipment   *string
	Athletes    *int
}

func (r *Repo) Create(ctx context.Context, n NewRequest) (*domain.TrainingRequest, error) {
	if n.Tags == nil {
		n.Tags = []string{}
	}
	return scanRequest(r.pool.QueryRow(ctx, `
		INSERT INTO training_requests
			(club_id, created_by, title, description, skill_level, tags, equipment, athletes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING `+requestCols,
		n.ClubID, nullIfEmpty(n.CreatedBy), strings.TrimSpace(n.Title), strings.TrimSpace(n.Description),
		string(n.SkillLevel), n.Tags, n.Equipment, n.Athletes))
}

func (r *Repo) GetByID(ctx context.Context, id string) (*domain.TrainingRequest, error) {
	req, err := scanRequest(r.pool.QueryRow(ctx,
		`SELECT `+requestCols+` FROM training_requests WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return req, err
}

// RequestUpdate is a partial patch of a draft request (nil = unchanged).
type RequestUpdate struct {
	Title       *string
	Description *string
	SkillLevel  *domain.SkillLevel
	Tags        *[]string
	Equipment   *string
	Athletes    *int
}

func (r *Repo) Update(ctx context.Context, id string, up RequestUpdate) (*domain.TrainingRequest, error) {
	set, args, i := []string{}, []any{}, 1
	add := func(col string, val any) {
		set = append(set, fmt.Sprintf("%s = $%d", col, i))
		args = append(args, val)
		i++
	}
	if up.Title != nil {
		if strings.TrimSpace(*up.Title) == "" {
			return nil, domain.ErrConflict
		}
		add("title", strings.TrimSpace(*up.Title))
	}
	if up.Description != nil {
		if strings.TrimSpace(*up.Description) == "" {
			return nil, domain.ErrConflict
		}
		add("description", strings.TrimSpace(*up.Description))
	}
	if up.SkillLevel != nil {
		add("skill_level", string(*up.SkillLevel))
	}
	if up.Tags != nil {
		tags := *up.Tags
		if tags == nil {
			tags = []string{}
		}
		add("tags", tags)
	}
	if up.Equipment != nil {
		add("equipment", trimOrNil(*up.Equipment))
	}
	if up.Athletes != nil {
		add("athletes", *up.Athletes)
	}
	if len(set) == 0 {
		return r.GetByID(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE training_requests SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), i, requestCols)
	req, err := scanRequest(r.pool.QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return req, err
}

// SetStatus moves a request through its lifecycle, refusing transitions from a
// state that no longer allows it (the `from` list).
func (r *Repo) SetStatus(ctx context.Context, id string, to domain.RequestStatus, from ...domain.RequestStatus) (*domain.TrainingRequest, error) {
	allowed := make([]string, 0, len(from))
	for _, s := range from {
		allowed = append(allowed, string(s))
	}
	req, err := scanRequest(r.pool.QueryRow(ctx, `
		UPDATE training_requests SET status = $2
		WHERE id = $1 AND status = ANY($3)
		RETURNING `+requestCols, id, string(to), allowed))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrConflict
	}
	return req, err
}

// Quote records the experts' verdict: how technical the exercise is, what it
// costs to implement, and the notes the club reads in its mailbox.
type Quote struct {
	Complexity domain.Complexity
	PriceCents int
	Notes      string
	ReviewedBy string
}

func (r *Repo) SaveQuote(ctx context.Context, id string, q Quote) (*domain.TrainingRequest, error) {
	req, err := scanRequest(r.pool.QueryRow(ctx, `
		UPDATE training_requests
		SET status = 'quoted', complexity = $2, quoted_price_cents = $3,
		    expert_notes = $4, reviewed_by = $5, reviewed_at = now()
		WHERE id = $1 AND status IN ('submitted', 'in_review', 'quoted')
		RETURNING `+requestCols,
		id, string(q.Complexity), q.PriceCents, trimOrNil(q.Notes), nullIfEmpty(q.ReviewedBy)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrConflict
	}
	return req, err
}

// RequestFilter narrows a request listing.
type RequestFilter struct {
	ClubID string
	Status domain.RequestStatus
	// Open restricts to requests waiting on DARF (the experts' queue).
	Open bool
}

// ListRequests returns requests newest-first, keyset-paginated.
func (r *Repo) ListRequests(ctx context.Context, f RequestFilter, cursorTime *time.Time, cursorID string, limit int) ([]*domain.TrainingRequest, error) {
	where, args, i := []string{}, []any{}, 1
	if f.ClubID != "" {
		where = append(where, fmt.Sprintf("club_id = $%d", i))
		args = append(args, f.ClubID)
		i++
	}
	if f.Status != "" {
		where = append(where, fmt.Sprintf("status = $%d", i))
		args = append(args, string(f.Status))
		i++
	}
	if f.Open {
		where = append(where, "status IN ('submitted', 'in_review')")
	}
	if cursorTime != nil {
		where = append(where, fmt.Sprintf("(created_at, id) < ($%d, $%d)", i, i+1))
		args = append(args, *cursorTime, cursorID)
		i += 2
	}
	q := `SELECT ` + requestCols + ` FROM training_requests`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", i)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*domain.TrainingRequest{}
	for rows.Next() {
		req, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, req)
	}
	return out, rows.Err()
}

func (r *Repo) Delete(ctx context.Context, id string) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM training_requests WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// AttachUpload records the reference video's object key.
func (r *Repo) AttachUpload(ctx context.Context, id, storageKey string) error {
	ct, err := r.pool.Exec(ctx,
		`UPDATE training_requests SET storage_key = $1, media_status = 'uploading' WHERE id = $2`,
		storageKey, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repo) BeginProcessing(ctx context.Context, id string) error {
	ct, err := r.pool.Exec(ctx,
		`UPDATE training_requests SET media_status = 'processing' WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ---- media.ProcessingStore implementation ----------------------------------

func (r *Repo) StorageKeyFor(ctx context.Context, requestID string) (string, error) {
	var key *string
	if err := r.pool.QueryRow(ctx,
		`SELECT storage_key FROM training_requests WHERE id = $1`, requestID).Scan(&key); err != nil {
		return "", err
	}
	if key == nil {
		return "", fmt.Errorf("training request %s has no storage key", requestID)
	}
	return *key, nil
}

func (r *Repo) MarkReady(ctx context.Context, requestID string, durationSeconds int, playbackURL, thumbnailURL string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE training_requests
		SET duration_seconds = $2, playback_url = $3,
		    thumbnail_url = CASE WHEN $4 <> '' THEN $4 ELSE thumbnail_url END,
		    media_status = 'ready'
		WHERE id = $1`, requestID, durationSeconds, playbackURL, thumbnailURL)
	return err
}

func (r *Repo) MarkFailed(ctx context.Context, requestID, reason string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE training_requests SET media_status = 'failed' WHERE id = $1`, requestID)
	return err
}

// ---- mailbox ----------------------------------------------------------------

// NewMessage is one mailbox entry to write.
type NewMessage struct {
	ClubID    string
	RequestID *string
	Sender    domain.MessageSender
	AuthorID  string
	Subject   string
	Body      string
}

func (r *Repo) CreateMessage(ctx context.Context, n NewMessage) (*domain.Message, error) {
	return scanMessage(r.pool.QueryRow(ctx, `
		INSERT INTO messages (club_id, request_id, sender, author_id, subject, body)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+messageCols,
		n.ClubID, n.RequestID, string(n.Sender), nullIfEmpty(n.AuthorID),
		strings.TrimSpace(n.Subject), strings.TrimSpace(n.Body)))
}

func (r *Repo) GetMessage(ctx context.Context, id string) (*domain.Message, error) {
	m, err := scanMessage(r.pool.QueryRow(ctx, `SELECT `+messageCols+` FROM messages WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return m, err
}

// ListMessages returns a club's mailbox newest-first, keyset-paginated.
func (r *Repo) ListMessages(ctx context.Context, clubID string, unreadOnly bool, requestID string, cursorTime *time.Time, cursorID string, limit int) ([]*domain.Message, error) {
	where, args, i := []string{"club_id = $1"}, []any{clubID}, 2
	if unreadOnly {
		where = append(where, "read_at IS NULL")
	}
	if requestID != "" {
		where = append(where, fmt.Sprintf("request_id = $%d", i))
		args = append(args, requestID)
		i++
	}
	if cursorTime != nil {
		where = append(where, fmt.Sprintf("(created_at, id) < ($%d, $%d)", i, i+1))
		args = append(args, *cursorTime, cursorID)
		i += 2
	}
	q := `SELECT ` + messageCols + ` FROM messages WHERE ` + strings.Join(where, " AND ") +
		fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", i)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*domain.Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *Repo) MarkRead(ctx context.Context, clubID, id string) (*domain.Message, error) {
	m, err := scanMessage(r.pool.QueryRow(ctx, `
		UPDATE messages SET read_at = COALESCE(read_at, now())
		WHERE id = $1 AND club_id = $2 RETURNING `+messageCols, id, clubID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return m, err
}

// UnreadCount powers the mailbox badge in the portal's navigation.
func (r *Repo) UnreadCount(ctx context.Context, clubID string) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM messages WHERE club_id = $1 AND sender = 'platform' AND read_at IS NULL`,
		clubID).Scan(&n)
	return n, err
}

// AuthorNames maps user ids to names for hydrating a mailbox page.
func (r *Repo) AuthorNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// ClubNames maps club ids to names for the admin request queue.
func (r *Repo) ClubNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM clubs WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func trimOrNil(s string) any {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return t
}
