// Package videos owns video persistence, the upload lifecycle, and processing
// callbacks. It implements media.ProcessingStore.
//
// A video with a club_id belongs to that club and is seen only by its students;
// a video without one is a general DARF training every club's students get.
package videos

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/darf/portal/internal/domain"
)

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

const videoCols = `id, club_id, trainer_id, title_ru, title_en, description_ru, description_en,
	skill_level, tags, duration_seconds, points, storage_key, playback_url, thumbnail_url,
	status, rejection_reason, published_at, created_at, updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanVideo(row scanner) (*domain.Video, error) {
	var v domain.Video
	var level, status string
	err := row.Scan(
		&v.ID, &v.ClubID, &v.TrainerID, &v.TitleRU, &v.TitleEN, &v.DescriptionRU, &v.DescriptionEN,
		&level, &v.Tags, &v.DurationSeconds, &v.Points, &v.StorageKey, &v.PlaybackURL,
		&v.ThumbnailURL, &status, &v.RejectionReason, &v.PublishedAt, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	v.SkillLevel = domain.SkillLevel(level)
	v.Status = domain.VideoStatus(status)
	return &v, nil
}

// NewVideo carries the insertable metadata for a draft video.
type NewVideo struct {
	ClubID        *string // nil = general DARF library (admin only)
	TrainerID     *string
	TitleRU       string
	TitleEN       *string
	DescriptionRU *string
	DescriptionEN *string
	SkillLevel    domain.SkillLevel
	Tags          []string
	Points        int
}

func (r *Repo) Create(ctx context.Context, n NewVideo) (*domain.Video, error) {
	if n.Tags == nil {
		n.Tags = []string{}
	}
	row := r.pool.QueryRow(ctx, `
		INSERT INTO videos
			(club_id, trainer_id, title_ru, title_en, description_ru, description_en,
			 skill_level, tags, points, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'draft')
		RETURNING `+videoCols,
		n.ClubID, n.TrainerID, n.TitleRU, n.TitleEN, n.DescriptionRU, n.DescriptionEN,
		string(n.SkillLevel), n.Tags, n.Points,
	)
	return scanVideo(row)
}

func (r *Repo) GetByID(ctx context.Context, id string) (*domain.Video, error) {
	v, err := scanVideo(r.pool.QueryRow(ctx, `SELECT `+videoCols+` FROM videos WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return v, err
}

// VideoUpdate is a partial metadata patch (nil = unchanged).
type VideoUpdate struct {
	TrainerID     *string
	ClearTrainer  bool
	TitleRU       *string
	TitleEN       *string
	DescriptionRU *string
	DescriptionEN *string
	SkillLevel    *domain.SkillLevel
	Tags          *[]string
	Points        *int
}

func (r *Repo) Update(ctx context.Context, id string, up VideoUpdate) (*domain.Video, error) {
	set, args, i := []string{}, []any{}, 1
	add := func(col string, val any) {
		set = append(set, fmt.Sprintf("%s = $%d", col, i))
		args = append(args, val)
		i++
	}
	if up.ClearTrainer {
		set = append(set, "trainer_id = NULL")
	} else if up.TrainerID != nil {
		add("trainer_id", *up.TrainerID)
	}
	if up.TitleRU != nil {
		add("title_ru", *up.TitleRU)
	}
	if up.TitleEN != nil {
		add("title_en", nilIfEmpty(up.TitleEN))
	}
	if up.DescriptionRU != nil {
		add("description_ru", nilIfEmpty(up.DescriptionRU))
	}
	if up.DescriptionEN != nil {
		add("description_en", nilIfEmpty(up.DescriptionEN))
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
	if up.Points != nil {
		add("points", *up.Points)
	}
	if len(set) == 0 {
		return r.GetByID(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE videos SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), i, videoCols)
	v, err := scanVideo(r.pool.QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return v, err
}

// AttachUpload records the master storage key and moves the video to 'uploading'.
func (r *Repo) AttachUpload(ctx context.Context, id, storageKey string) error {
	ct, err := r.pool.Exec(ctx,
		`UPDATE videos SET storage_key = $1, status = 'uploading' WHERE id = $2`,
		storageKey, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// BeginProcessing moves 'uploading' -> 'processing'.
func (r *Repo) BeginProcessing(ctx context.Context, id string) error {
	ct, err := r.pool.Exec(ctx, `UPDATE videos SET status = 'processing' WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// SetThumbnail overrides the thumbnail URL (custom upload).
func (r *Repo) SetThumbnail(ctx context.Context, id, url string) (*domain.Video, error) {
	v, err := scanVideo(r.pool.QueryRow(ctx,
		`UPDATE videos SET thumbnail_url = $1 WHERE id = $2 RETURNING `+videoCols, url, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return v, err
}

// Publish transitions ready -> published and stamps published_at.
func (r *Repo) Publish(ctx context.Context, id string) (*domain.Video, error) {
	v, err := scanVideo(r.pool.QueryRow(ctx, `
		UPDATE videos
		SET status = 'published', published_at = COALESCE(published_at, now())
		WHERE id = $1 AND status = 'ready'
		RETURNING `+videoCols, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrConflict // not found or not in 'ready'
	}
	return v, err
}

// Archive transitions any non-archived video to 'archived'.
func (r *Repo) Archive(ctx context.Context, id string) (*domain.Video, error) {
	v, err := scanVideo(r.pool.QueryRow(ctx,
		`UPDATE videos SET status = 'archived' WHERE id = $1 RETURNING `+videoCols, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return v, err
}

// Moderate applies a DARF decision on a club upload: approve (-> published) or
// reject with a reason the club sees on the video.
func (r *Repo) Moderate(ctx context.Context, id string, approve bool, reason string) (*domain.Video, error) {
	var q string
	var args []any
	if approve {
		q = `UPDATE videos SET status = 'published', published_at = COALESCE(published_at, now()),
			rejection_reason = NULL WHERE id = $1 RETURNING ` + videoCols
		args = []any{id}
	} else {
		q = `UPDATE videos SET status = 'rejected', rejection_reason = $2 WHERE id = $1 RETURNING ` + videoCols
		args = []any{id, reason}
	}
	v, err := scanVideo(r.pool.QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return v, err
}

func (r *Repo) Delete(ctx context.Context, id string) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM videos WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func nilIfEmpty(s *string) *string {
	if s == nil {
		return nil
	}
	if strings.TrimSpace(*s) == "" {
		return nil
	}
	return s
}
