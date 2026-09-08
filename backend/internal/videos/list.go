package videos

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/darf/portal/internal/domain"
)

// ListFilter narrows video listings.
type ListFilter struct {
	// ClubID scopes to one club's own uploads. Empty means no club restriction,
	// which is the admin view.
	ClubID string
	// IncludeGeneral widens a club listing to also show the DARF library.
	IncludeGeneral bool
	// GeneralOnly restricts to the DARF library (the admin's library screen).
	GeneralOnly bool
	TrainerID   string
	Status      domain.VideoStatus
	SkillLevel  domain.SkillLevel
	Search      string // ILIKE on title_ru/title_en
}

func (f ListFilter) where(startIdx int) ([]string, []any, int) {
	where, args, i := []string{}, []any{}, startIdx
	addEq := func(col string, val any) {
		where = append(where, fmt.Sprintf("%s = $%d", col, i))
		args = append(args, val)
		i++
	}
	switch {
	case f.GeneralOnly:
		where = append(where, "club_id IS NULL")
	case f.ClubID != "" && f.IncludeGeneral:
		where = append(where, fmt.Sprintf("(club_id = $%d OR club_id IS NULL)", i))
		args = append(args, f.ClubID)
		i++
	case f.ClubID != "":
		addEq("club_id", f.ClubID)
	}
	if f.TrainerID != "" {
		addEq("trainer_id", f.TrainerID)
	}
	if f.Status != "" {
		addEq("status", string(f.Status))
	}
	if f.SkillLevel != "" {
		addEq("skill_level", string(f.SkillLevel))
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		where = append(where, fmt.Sprintf("(title_ru ILIKE $%d OR title_en ILIKE $%d)", i, i))
		args = append(args, "%"+s+"%")
		i++
	}
	return where, args, i
}

// List returns videos ordered by (created_at DESC, id DESC), keyset-paginated.
// Pass limit+1 to detect a next page.
func (r *Repo) List(ctx context.Context, f ListFilter, cursorTime *time.Time, cursorID string, limit int) ([]*domain.Video, error) {
	where, args, i := f.where(1)
	if cursorTime != nil {
		where = append(where, fmt.Sprintf("(created_at, id) < ($%d, $%d)", i, i+1))
		args = append(args, *cursorTime, cursorID)
		i += 2
	}
	q := `SELECT ` + videoCols + ` FROM videos`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d", i)
	args = append(args, limit)
	return r.query(ctx, q, args)
}

// ListPublished returns the published feed for one student's club: the DARF
// library plus that club's own trainings, newest first.
func (r *Repo) ListPublished(ctx context.Context, clubID string, level domain.SkillLevel, cursorTime *time.Time, cursorID string, limit int) ([]*domain.Video, error) {
	where := []string{"status = 'published'", "published_at IS NOT NULL"}
	args := []any{}
	i := 1
	if clubID != "" {
		where = append(where, fmt.Sprintf("(club_id IS NULL OR club_id = $%d)", i))
		args = append(args, clubID)
		i++
	} else {
		where = append(where, "club_id IS NULL")
	}
	if level != "" {
		where = append(where, fmt.Sprintf("skill_level = $%d", i))
		args = append(args, string(level))
		i++
	}
	if cursorTime != nil {
		where = append(where, fmt.Sprintf("(published_at, id) < ($%d, $%d)", i, i+1))
		args = append(args, *cursorTime, cursorID)
		i += 2
	}
	q := `SELECT ` + videoCols + ` FROM videos WHERE ` + strings.Join(where, " AND ") +
		fmt.Sprintf(" ORDER BY published_at DESC, id DESC LIMIT $%d", i)
	args = append(args, limit)
	return r.query(ctx, q, args)
}

func (r *Repo) query(ctx context.Context, q string, args []any) ([]*domain.Video, error) {
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*domain.Video{}
	for rows.Next() {
		v, err := scanVideo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---- media.ProcessingStore implementation ----------------------------------

func (r *Repo) StorageKeyFor(ctx context.Context, videoID string) (string, error) {
	var key *string
	err := r.pool.QueryRow(ctx, `SELECT storage_key FROM videos WHERE id = $1`, videoID).Scan(&key)
	if err != nil {
		return "", err
	}
	if key == nil {
		return "", fmt.Errorf("video %s has no storage key", videoID)
	}
	return *key, nil
}

func (r *Repo) MarkReady(ctx context.Context, videoID string, durationSeconds int, playbackURL, thumbnailURL string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE videos
		SET duration_seconds = $2,
		    playback_url = $3,
		    thumbnail_url = CASE WHEN $4 <> '' THEN $4 ELSE thumbnail_url END,
		    status = 'ready'
		WHERE id = $1`,
		videoID, durationSeconds, playbackURL, thumbnailURL)
	return err
}

func (r *Repo) MarkFailed(ctx context.Context, videoID, reason string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE videos SET status = 'failed', rejection_reason = $2 WHERE id = $1`,
		videoID, reason)
	return err
}
