package analytics

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/darf/portal/internal/domain"
)

// Scope restricts analytics to an instructor and/or a single video. An empty
// field means "no restriction on that axis".
type Scope struct {
	InstructorID string
	VideoID      string
}

// Totals are the summed rollup columns over a window. Derived metrics are
// computed from these (see view.Metrics).
type Totals struct {
	Impressions           int64
	Views                 int64
	UniqueViewers         int64
	Completes             int64
	WatchSeconds          int64
	Likes                 int64
	Shares                int64
	FollowsGained         int64
	RatingsCount          int64
	RatingsSum            int64
	WeightedDurationViews int64 // Σ(views × duration) — denominator for avg watch %
}

// buildScope appends daily_video_stats scope predicates starting at $idx.
func buildScope(s Scope, from, to time.Time, idx int) (string, []any, int) {
	where := []string{fmt.Sprintf("s.date >= $%d AND s.date <= $%d", idx, idx+1)}
	args := []any{from, to}
	idx += 2
	if s.InstructorID != "" {
		where = append(where, fmt.Sprintf("v.instructor_id = $%d", idx))
		args = append(args, s.InstructorID)
		idx++
	}
	if s.VideoID != "" {
		where = append(where, fmt.Sprintf("s.video_id = $%d", idx))
		args = append(args, s.VideoID)
		idx++
	}
	return strings.Join(where, " AND "), args, idx
}

// VideoOwner returns the instructor id owning a video (for ownership checks).
func (r *Repo) VideoOwner(ctx context.Context, videoID string) (string, error) {
	var owner string
	err := r.pool.QueryRow(ctx, `SELECT instructor_id FROM videos WHERE id = $1`, videoID).Scan(&owner)
	return owner, err
}

func (r *Repo) Totals(ctx context.Context, s Scope, from, to time.Time) (Totals, error) {
	whereSQL, args, _ := buildScope(s, from, to, 1)
	var t Totals
	err := r.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(s.impressions),0), COALESCE(SUM(s.views),0),
			COALESCE(SUM(s.unique_viewers),0), COALESCE(SUM(s.completes),0),
			COALESCE(SUM(s.total_watch_seconds),0), COALESCE(SUM(s.likes),0),
			COALESCE(SUM(s.shares),0), COALESCE(SUM(s.follows_gained),0),
			COALESCE(SUM(s.ratings_count),0), COALESCE(SUM(s.ratings_sum),0),
			COALESCE(SUM(s.views * v.duration_seconds),0)
		FROM daily_video_stats s
		JOIN videos v ON v.id = s.video_id
		WHERE `+whereSQL,
		args...,
	).Scan(&t.Impressions, &t.Views, &t.UniqueViewers, &t.Completes, &t.WatchSeconds,
		&t.Likes, &t.Shares, &t.FollowsGained, &t.RatingsCount, &t.RatingsSum,
		&t.WeightedDurationViews)
	return t, err
}

// Point is one timeseries bucket.
type Point struct {
	Date  time.Time `json:"date"`
	Value float64   `json:"value"`
}

// Timeseries returns the requested metric bucketed by interval (day|week|month).
func (r *Repo) Timeseries(ctx context.Context, s Scope, metric, interval string, from, to time.Time) ([]Point, error) {
	bucket := "s.date"
	switch interval {
	case "week":
		bucket = "date_trunc('week', s.date)::date"
	case "month":
		bucket = "date_trunc('month', s.date)::date"
	}
	whereSQL, args, _ := buildScope(s, from, to, 1)
	q := `
		SELECT ` + bucket + ` AS bucket,
			COALESCE(SUM(s.views),0), COALESCE(SUM(s.total_watch_seconds),0),
			COALESCE(SUM(s.impressions),0), COALESCE(SUM(s.completes),0),
			COALESCE(SUM(s.unique_viewers),0), COALESCE(SUM(s.likes),0),
			COALESCE(SUM(s.shares),0), COALESCE(SUM(s.follows_gained),0)
		FROM daily_video_stats s
		JOIN videos v ON v.id = s.video_id
		WHERE ` + whereSQL + `
		GROUP BY bucket ORDER BY bucket`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Point{}
	for rows.Next() {
		var d time.Time
		var views, watch, impressions, completes, unique, likes, shares, follows int64
		if err := rows.Scan(&d, &views, &watch, &impressions, &completes, &unique, &likes, &shares, &follows); err != nil {
			return nil, err
		}
		out = append(out, Point{Date: d, Value: pickMetric(metric, views, watch, impressions, completes, unique, likes, shares, follows)})
	}
	return out, rows.Err()
}

func pickMetric(metric string, views, watch, impressions, completes, unique, likes, shares, follows int64) float64 {
	switch metric {
	case "watch_time":
		return float64(watch)
	case "impressions":
		return float64(impressions)
	case "unique_viewers":
		return float64(unique)
	case "completes":
		return float64(completes)
	case "likes":
		return float64(likes)
	case "shares":
		return float64(shares)
	case "follows":
		return float64(follows)
	case "completion_rate":
		return pct(completes, views)
	case "ctr":
		return pct(views, impressions)
	default: // "views"
		return float64(views)
	}
}

func pct(num, den int64) float64 {
	if den == 0 {
		return 0
	}
	return float64(num) / float64(den) * 100
}

// TopVideo is a ranked video row with labels for display.
type TopVideo struct {
	VideoID        string            `json:"video_id"`
	TitleRU        string            `json:"title_ru"`
	TitleEN        *string           `json:"title_en"`
	Sport          domain.Sport      `json:"sport"`
	SkillLevel     domain.SkillLevel `json:"skill_level"`
	ThumbnailURL   *string           `json:"thumbnail_url"`
	InstructorID   string            `json:"instructor_id"`
	InstructorRU   string            `json:"instructor_name_ru"`
	Views          int64             `json:"views"`
	WatchSeconds   int64             `json:"watch_seconds"`
	Completes      int64             `json:"completes"`
	CompletionRate float64           `json:"completion_rate"`
}

var topSortExpr = map[string]string{
	"views":           "SUM(s.views)",
	"watch_time":      "SUM(s.total_watch_seconds)",
	"impressions":     "SUM(s.impressions)",
	"completion_rate": "SUM(s.completes)::float / NULLIF(SUM(s.views),0)",
}

func (r *Repo) TopVideos(ctx context.Context, s Scope, sort string, from, to time.Time, limit int) ([]TopVideo, error) {
	orderExpr, ok := topSortExpr[sort]
	if !ok {
		orderExpr = topSortExpr["views"]
	}
	whereSQL, args, idx := buildScope(s, from, to, 1)
	args = append(args, limit)
	q := `
		SELECT s.video_id, v.title_ru, v.title_en, v.sport, v.skill_level, v.thumbnail_url,
			v.instructor_id, i.name_ru,
			COALESCE(SUM(s.views),0), COALESCE(SUM(s.total_watch_seconds),0),
			COALESCE(SUM(s.completes),0)
		FROM daily_video_stats s
		JOIN videos v ON v.id = s.video_id
		JOIN instructors i ON i.id = v.instructor_id
		WHERE ` + whereSQL + `
		GROUP BY s.video_id, v.title_ru, v.title_en, v.sport, v.skill_level, v.thumbnail_url, v.instructor_id, i.name_ru
		ORDER BY ` + orderExpr + ` DESC NULLS LAST
		LIMIT $` + fmt.Sprint(idx)
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TopVideo{}
	for rows.Next() {
		var t TopVideo
		var sport, level string
		if err := rows.Scan(&t.VideoID, &t.TitleRU, &t.TitleEN, &sport, &level, &t.ThumbnailURL,
			&t.InstructorID, &t.InstructorRU, &t.Views, &t.WatchSeconds, &t.Completes); err != nil {
			return nil, err
		}
		t.Sport = domain.Sport(sport)
		t.SkillLevel = domain.SkillLevel(level)
		t.CompletionRate = pct(t.Completes, t.Views)
		out = append(out, t)
	}
	return out, rows.Err()
}

// RetentionCurve returns the 10-decile retention fractions (0..1) for a video.
func (r *Repo) RetentionCurve(ctx context.Context, videoID string, from, to time.Time) ([]float64, int64, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT retention_buckets, views FROM daily_video_stats
		WHERE video_id = $1 AND date >= $2 AND date <= $3`,
		videoID, from, to)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	sum := make([]int64, 10)
	var totalViews int64
	for rows.Next() {
		var buckets []int64
		var views int64
		if err := rows.Scan(&buckets, &views); err != nil {
			return nil, 0, err
		}
		totalViews += views
		for i := 0; i < 10 && i < len(buckets); i++ {
			sum[i] += buckets[i]
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	curve := make([]float64, 10)
	for i := 0; i < 10; i++ {
		if totalViews > 0 {
			curve[i] = float64(sum[i]) / float64(totalViews)
		}
	}
	return curve, totalViews, nil
}

// RatingDistribution returns counts of ratings 1..5 for a video over a window,
// summed element-wise from the rollup's ratings_hist arrays.
func (r *Repo) RatingDistribution(ctx context.Context, videoID string, from, to time.Time) ([]int64, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT ratings_hist FROM daily_video_stats
		WHERE video_id = $1 AND date >= $2 AND date <= $3`,
		videoID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sum := make([]int64, 5)
	for rows.Next() {
		var hist []int64
		if err := rows.Scan(&hist); err != nil {
			return nil, err
		}
		for i := 0; i < 5 && i < len(hist); i++ {
			sum[i] += hist[i]
		}
	}
	return sum, rows.Err()
}

// Bucket is one labelled breakdown row.
type Bucket struct {
	Key          string `json:"key"`
	Views        int64  `json:"views"`
	WatchSeconds int64  `json:"watch_seconds"`
	Completes    int64  `json:"completes"`
}

// Audience holds the dimensional breakdowns for the audience screen.
type Audience struct {
	Sport      []Bucket `json:"sport"`
	SkillLevel []Bucket `json:"skill_level"`
	Platform   []Bucket `json:"platform"`
	Language   []Bucket `json:"language"`
	Country    []Bucket `json:"country"`
}

func (r *Repo) Audience(ctx context.Context, s Scope, from, to time.Time) (Audience, error) {
	var a Audience
	var err error
	// sport / skill_level come from daily_video_stats joined to videos.
	if a.Sport, err = r.groupByVideoDim(ctx, s, from, to, "v.sport"); err != nil {
		return a, err
	}
	if a.SkillLevel, err = r.groupByVideoDim(ctx, s, from, to, "v.skill_level"); err != nil {
		return a, err
	}
	// platform / language / country come from daily_audience_stats.
	if a.Platform, err = r.groupByAudienceDim(ctx, s, from, to, "platform"); err != nil {
		return a, err
	}
	if a.Language, err = r.groupByAudienceDim(ctx, s, from, to, "language"); err != nil {
		return a, err
	}
	if a.Country, err = r.groupByAudienceDim(ctx, s, from, to, "country"); err != nil {
		return a, err
	}
	return a, nil
}

func (r *Repo) groupByVideoDim(ctx context.Context, s Scope, from, to time.Time, dim string) ([]Bucket, error) {
	whereSQL, args, _ := buildScope(s, from, to, 1)
	q := `
		SELECT ` + dim + `::text AS k,
			COALESCE(SUM(s.views),0), COALESCE(SUM(s.total_watch_seconds),0), COALESCE(SUM(s.completes),0)
		FROM daily_video_stats s
		JOIN videos v ON v.id = s.video_id
		WHERE ` + whereSQL + `
		GROUP BY k ORDER BY 2 DESC`
	return r.scanBuckets(ctx, q, args)
}

func (r *Repo) groupByAudienceDim(ctx context.Context, s Scope, from, to time.Time, dim string) ([]Bucket, error) {
	// daily_audience_stats is aliased as s and joined to videos for scoping.
	where := []string{"s.date >= $1 AND s.date <= $2"}
	args := []any{from, to}
	idx := 3
	if s.InstructorID != "" {
		where = append(where, fmt.Sprintf("v.instructor_id = $%d", idx))
		args = append(args, s.InstructorID)
		idx++
	}
	if s.VideoID != "" {
		where = append(where, fmt.Sprintf("s.video_id = $%d", idx))
		args = append(args, s.VideoID)
		idx++
	}
	q := `
		SELECT COALESCE(` + dim + `::text, 'unknown') AS k,
			COALESCE(SUM(s.views),0), COALESCE(SUM(s.watch_seconds),0), COALESCE(SUM(s.completes),0)
		FROM daily_audience_stats s
		JOIN videos v ON v.id = s.video_id
		WHERE ` + strings.Join(where, " AND ") + `
		GROUP BY k ORDER BY 2 DESC`
	return r.scanBuckets(ctx, q, args)
}

func (r *Repo) scanBuckets(ctx context.Context, q string, args []any) ([]Bucket, error) {
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bucket{}
	for rows.Next() {
		var b Bucket
		if err := rows.Scan(&b.Key, &b.Views, &b.WatchSeconds, &b.Completes); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
