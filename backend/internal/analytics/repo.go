package analytics

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

// VideoDay identifies a video rollup cell.
type VideoDay struct {
	VideoID string
	Date    time.Time // date at UTC midnight
}

// StudentDay identifies a student rollup cell.
type StudentDay struct {
	StudentID string
	Date      time.Time
}

func utcDate(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

// InsertEvents appends raw events (deduping on client_event_id) and returns the
// rollup cells touched, so the caller can recompute exactly those.
func (r *Repo) InsertEvents(ctx context.Context, b Batch) (accepted int, videoDays []VideoDay, studentDays []StudentDay, err error) {
	if len(b.Events) == 0 {
		return 0, nil, nil, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, nil, nil, err
	}
	defer tx.Rollback(ctx)

	seenVideo := make(map[VideoDay]struct{})
	seenStudent := make(map[StudentDay]struct{})
	batch := &pgx.Batch{}
	for _, e := range b.Events {
		batch.Queue(`
			INSERT INTO analytics_events
				(video_id, student_id, app_user_id, type, position_seconds, watch_seconds,
				 value, session_id, client_event_id, occurred_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (client_event_id) WHERE client_event_id IS NOT NULL DO NOTHING`,
			e.VideoID, b.StudentID, b.AppUserID, string(e.Type), e.PositionSeconds,
			e.WatchSeconds, e.Value, e.SessionID, e.ClientEventID, e.OccurredAt,
		)
		day := utcDate(e.OccurredAt)
		vk := VideoDay{VideoID: e.VideoID, Date: day}
		if _, ok := seenVideo[vk]; !ok {
			seenVideo[vk] = struct{}{}
			videoDays = append(videoDays, vk)
		}
		if b.StudentID != nil {
			sk := StudentDay{StudentID: *b.StudentID, Date: day}
			if _, ok := seenStudent[sk]; !ok {
				seenStudent[sk] = struct{}{}
				studentDays = append(studentDays, sk)
			}
		}
	}

	br := tx.SendBatch(ctx, batch)
	for i := 0; i < len(b.Events); i++ {
		ct, e := br.Exec()
		if e != nil {
			br.Close()
			return 0, nil, nil, e
		}
		accepted += int(ct.RowsAffected())
	}
	if err := br.Close(); err != nil {
		return 0, nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, nil, nil, err
	}
	return accepted, videoDays, studentDays, nil
}

// RecomputeVideoDay rebuilds daily_video_stats for one (video, date) across
// every club whose students watched it that day.
func (r *Repo) RecomputeVideoDay(ctx context.Context, k VideoDay) error {
	var duration int
	if err := r.pool.QueryRow(ctx, `SELECT duration_seconds FROM videos WHERE id = $1`, k.VideoID).
		Scan(&duration); err != nil {
		return err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT e.app_user_id, e.student_id, s.club_id, e.type, e.position_seconds,
		       e.watch_seconds, e.value, e.session_id
		FROM analytics_events e
		LEFT JOIN students s ON s.id = e.student_id
		WHERE e.video_id = $1 AND (e.occurred_at AT TIME ZONE 'UTC')::date = $2`,
		k.VideoID, k.Date)
	if err != nil {
		return err
	}
	// Group by the watching club: a general DARF training is watched by many
	// clubs, and each of them must only ever see its own numbers.
	byClub := map[string][]rawEvent{}
	clubIDs := map[string]*string{}
	for rows.Next() {
		var e rawEvent
		var typ string
		var clubID *string
		if err := rows.Scan(&e.AppUserID, &e.StudentID, &clubID, &typ, &e.PositionSeconds,
			&e.WatchSeconds, &e.Value, &e.SessionID); err != nil {
			rows.Close()
			return err
		}
		e.Type = eventType(typ)
		key := ""
		if clubID != nil {
			key = *clubID
		}
		byClub[key] = append(byClub[key], e)
		clubIDs[key] = clubID
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`DELETE FROM daily_video_stats WHERE video_id = $1 AND date = $2`, k.VideoID, k.Date); err != nil {
		return err
	}
	for key, events := range byClub {
		s := ComputeDailyStats(duration, events)
		if _, err := tx.Exec(ctx, `
			INSERT INTO daily_video_stats
				(video_id, club_id, date, starts, completes, unique_students,
				 total_watch_seconds, ratings_count, ratings_sum, retention_buckets,
				 ratings_hist, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11, now())`,
			k.VideoID, clubIDs[key], k.Date, s.Starts, s.Completes, s.UniqueStudents,
			s.WatchSeconds, s.RatingsCount, s.RatingsSum, s.Retention[:], s.RatingsHist[:]); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// RecomputeStudentDay rebuilds student_video_stats for one (student, date).
// Points follow the video's own value and are only earned on completion.
func (r *Repo) RecomputeStudentDay(ctx context.Context, k StudentDay) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`DELETE FROM student_video_stats WHERE student_id = $1 AND date = $2`,
		k.StudentID, k.Date); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO student_video_stats
			(student_id, video_id, club_id, date, starts, practices, watch_seconds, points_earned)
		SELECT e.student_id, e.video_id, st.club_id, $2::date,
			count(*) FILTER (WHERE e.type = 'view_start'),
			count(*) FILTER (WHERE e.type = 'view_complete'),
			COALESCE(SUM(e.watch_seconds), 0),
			count(*) FILTER (WHERE e.type = 'view_complete') * MAX(v.points)
		FROM analytics_events e
		JOIN students st ON st.id = e.student_id
		JOIN videos v ON v.id = e.video_id
		WHERE e.student_id = $1 AND (e.occurred_at AT TIME ZONE 'UTC')::date = $2
		GROUP BY e.student_id, e.video_id, st.club_id`,
		k.StudentID, k.Date); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RecomputeAll rebuilds every rollup cell from raw events (used by the seeder
// and for full reconciliation).
func (r *Repo) RecomputeAll(ctx context.Context) error {
	videoDays, err := r.distinctVideoDays(ctx)
	if err != nil {
		return err
	}
	for _, k := range videoDays {
		if err := r.RecomputeVideoDay(ctx, k); err != nil {
			return err
		}
	}
	studentDays, err := r.distinctStudentDays(ctx)
	if err != nil {
		return err
	}
	for _, k := range studentDays {
		if err := r.RecomputeStudentDay(ctx, k); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) distinctVideoDays(ctx context.Context) ([]VideoDay, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT video_id, (occurred_at AT TIME ZONE 'UTC')::date FROM analytics_events`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VideoDay{}
	for rows.Next() {
		var k VideoDay
		if err := rows.Scan(&k.VideoID, &k.Date); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (r *Repo) distinctStudentDays(ctx context.Context) ([]StudentDay, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT student_id, (occurred_at AT TIME ZONE 'UTC')::date
		FROM analytics_events WHERE student_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StudentDay{}
	for rows.Next() {
		var k StudentDay
		if err := rows.Scan(&k.StudentID, &k.Date); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
