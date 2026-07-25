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

// DayKey identifies a rollup cell.
type DayKey struct {
	VideoID string
	Date    time.Time // date at UTC midnight
}

func utcDate(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

// InsertEvents appends raw events (deduping on client_event_id) and returns the
// set of (video_id, date) cells touched, so the caller can recompute them.
func (r *Repo) InsertEvents(ctx context.Context, b Batch) (accepted int, affected []DayKey, err error) {
	if len(b.Events) == 0 {
		return 0, nil, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback(ctx)

	seen := make(map[DayKey]struct{})
	batch := &pgx.Batch{}
	for _, e := range b.Events {
		batch.Queue(`
			INSERT INTO analytics_events
				(video_id, app_user_id, type, position_seconds, watch_seconds, value,
				 session_id, platform, language, country, client_event_id, occurred_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (client_event_id) WHERE client_event_id IS NOT NULL DO NOTHING`,
			e.VideoID, b.AppUserID, string(e.Type), e.PositionSeconds, e.WatchSeconds, e.Value,
			e.SessionID, platformArg(b.Platform), languageArg(b.Language), b.Country,
			e.ClientEventID, e.OccurredAt,
		)
		key := DayKey{VideoID: e.VideoID, Date: utcDate(e.OccurredAt)}
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			affected = append(affected, key)
		}
	}

	br := tx.SendBatch(ctx, batch)
	for i := 0; i < len(b.Events); i++ {
		ct, e := br.Exec()
		if e != nil {
			br.Close()
			return 0, nil, e
		}
		accepted += int(ct.RowsAffected())
	}
	if err := br.Close(); err != nil {
		return 0, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, nil, err
	}
	return accepted, affected, nil
}

// RecomputeDay rebuilds daily_video_stats for one (video, date) from raw events.
func (r *Repo) RecomputeDay(ctx context.Context, k DayKey) error {
	var duration int
	if err := r.pool.QueryRow(ctx, `SELECT duration_seconds FROM videos WHERE id = $1`, k.VideoID).
		Scan(&duration); err != nil {
		return err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT app_user_id, type, position_seconds, watch_seconds, value, session_id
		FROM analytics_events
		WHERE video_id = $1 AND (occurred_at AT TIME ZONE 'UTC')::date = $2`,
		k.VideoID, k.Date)
	if err != nil {
		return err
	}
	events := []rawEvent{}
	for rows.Next() {
		var e rawEvent
		var typ string
		if err := rows.Scan(&e.AppUserID, &typ, &e.PositionSeconds, &e.WatchSeconds, &e.Value, &e.SessionID); err != nil {
			rows.Close()
			return err
		}
		e.Type = eventType(typ)
		events = append(events, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	s := ComputeDailyStats(duration, events)
	buckets := make([]int, 10)
	for i := 0; i < 10; i++ {
		buckets[i] = s.Retention[i]
	}
	hist := make([]int, 5)
	for i := 0; i < 5; i++ {
		hist[i] = s.RatingsHist[i]
	}

	_, err = r.pool.Exec(ctx, `
		INSERT INTO daily_video_stats
			(video_id, date, impressions, views, unique_viewers, completes,
			 total_watch_seconds, likes, shares, follows_gained, ratings_count,
			 ratings_sum, retention_buckets, ratings_hist, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14, now())
		ON CONFLICT (video_id, date) DO UPDATE SET
			impressions = EXCLUDED.impressions,
			views = EXCLUDED.views,
			unique_viewers = EXCLUDED.unique_viewers,
			completes = EXCLUDED.completes,
			total_watch_seconds = EXCLUDED.total_watch_seconds,
			likes = EXCLUDED.likes,
			shares = EXCLUDED.shares,
			follows_gained = EXCLUDED.follows_gained,
			ratings_count = EXCLUDED.ratings_count,
			ratings_sum = EXCLUDED.ratings_sum,
			retention_buckets = EXCLUDED.retention_buckets,
			ratings_hist = EXCLUDED.ratings_hist,
			updated_at = now()`,
		k.VideoID, k.Date, s.Impressions, s.Views, s.UniqueViewers, s.Completes,
		s.TotalWatchSeconds, s.Likes, s.Shares, s.FollowsGained, s.RatingsCount,
		s.RatingsSum, buckets, hist,
	)
	return err
}

// RecomputeAudienceDay rebuilds daily_audience_stats for one (video, date) by
// aggregating raw events across the platform/language/country dimensions.
func (r *Repo) RecomputeAudienceDay(ctx context.Context, k DayKey) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`DELETE FROM daily_audience_stats WHERE video_id = $1 AND date = $2`,
		k.VideoID, k.Date); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO daily_audience_stats
			(date, video_id, platform, language, country, views, watch_seconds, completes)
		SELECT $2::date, $1, platform, language, country,
			COUNT(*) FILTER (WHERE type = 'view_start'),
			COALESCE(SUM(watch_seconds), 0),
			COUNT(*) FILTER (WHERE type = 'view_complete')
		FROM analytics_events
		WHERE video_id = $1 AND (occurred_at AT TIME ZONE 'UTC')::date = $2
		GROUP BY platform, language, country`,
		k.VideoID, k.Date); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RecomputeAll rebuilds every rollup cell from raw events (used by the seeder
// and for full reconciliation).
func (r *Repo) RecomputeAll(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT video_id, (occurred_at AT TIME ZONE 'UTC')::date
		FROM analytics_events`)
	if err != nil {
		return err
	}
	keys := []DayKey{}
	for rows.Next() {
		var k DayKey
		if err := rows.Scan(&k.VideoID, &k.Date); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, k := range keys {
		if err := r.RecomputeDay(ctx, k); err != nil {
			return err
		}
		if err := r.RecomputeAudienceDay(ctx, k); err != nil {
			return err
		}
	}
	return nil
}
