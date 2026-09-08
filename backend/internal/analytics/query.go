package analytics

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/darf/portal/internal/domain"
)

// Scope restricts analytics to a club, a video and/or a student. An empty field
// means "no restriction on that axis"; an empty ClubID is platform-wide and is
// only ever used by DARF staff endpoints.
type Scope struct {
	ClubID    string
	VideoID   string
	StudentID string
}

// Totals are the summed rollup columns over a window. Derived metrics (rates,
// averages) are computed from these.
type Totals struct {
	Starts         int64
	Practices      int64
	WatchSeconds   int64
	Points         int64
	ActiveStudents int64
	VideosWatched  int64
	RatingsCount   int64
	RatingsSum     int64
}

// buildScope appends student_video_stats predicates starting at $idx.
func buildScope(s Scope, from, to time.Time, idx int) (string, []any, int) {
	where := []string{fmt.Sprintf("s.date >= $%d AND s.date <= $%d", idx, idx+1)}
	args := []any{from, to}
	idx += 2
	if s.ClubID != "" {
		where = append(where, fmt.Sprintf("s.club_id = $%d", idx))
		args = append(args, s.ClubID)
		idx++
	}
	if s.VideoID != "" {
		where = append(where, fmt.Sprintf("s.video_id = $%d", idx))
		args = append(args, s.VideoID)
		idx++
	}
	if s.StudentID != "" {
		where = append(where, fmt.Sprintf("s.student_id = $%d", idx))
		args = append(args, s.StudentID)
		idx++
	}
	return strings.Join(where, " AND "), args, idx
}

func (r *Repo) Totals(ctx context.Context, s Scope, from, to time.Time) (Totals, error) {
	whereSQL, args, _ := buildScope(s, from, to, 1)
	var t Totals
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(s.starts),0), COALESCE(SUM(s.practices),0),
			COALESCE(SUM(s.watch_seconds),0), COALESCE(SUM(s.points_earned),0),
			COUNT(DISTINCT s.student_id), COUNT(DISTINCT s.video_id)
		FROM student_video_stats s
		WHERE `+whereSQL, args...).
		Scan(&t.Starts, &t.Practices, &t.WatchSeconds, &t.Points, &t.ActiveStudents, &t.VideosWatched)
	if err != nil {
		return t, err
	}
	// Ratings live on the video rollup, which is also where the club dimension
	// is kept for videos a club did not upload itself.
	ratingWhere, ratingArgs := videoStatsScope(s, from, to)
	err = r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(ratings_count),0), COALESCE(SUM(ratings_sum),0)
		FROM daily_video_stats s WHERE `+ratingWhere, ratingArgs...).
		Scan(&t.RatingsCount, &t.RatingsSum)
	return t, err
}

// videoStatsScope builds the equivalent predicate against daily_video_stats,
// which carries the club of the watching student rather than the owning club.
func videoStatsScope(s Scope, from, to time.Time) (string, []any) {
	where := []string{"s.date >= $1 AND s.date <= $2"}
	args := []any{from, to}
	i := 3
	if s.ClubID != "" {
		where = append(where, fmt.Sprintf("s.club_id = $%d", i))
		args = append(args, s.ClubID)
		i++
	}
	if s.VideoID != "" {
		where = append(where, fmt.Sprintf("s.video_id = $%d", i))
		args = append(args, s.VideoID)
		i++
	}
	return strings.Join(where, " AND "), args
}

// RosterSize returns how many students the club has on its books, which is the
// denominator for "how much of the squad is actually training".
func (r *Repo) RosterSize(ctx context.Context, clubID string) (int64, error) {
	var n int64
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM students WHERE club_id = $1`, clubID).Scan(&n)
	return n, err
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
			COALESCE(SUM(s.practices),0), COALESCE(SUM(s.watch_seconds),0),
			COALESCE(SUM(s.starts),0), COUNT(DISTINCT s.student_id),
			COUNT(DISTINCT s.video_id), COALESCE(SUM(s.points_earned),0)
		FROM student_video_stats s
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
		var practices, watch, starts, students, videos, points int64
		if err := rows.Scan(&d, &practices, &watch, &starts, &students, &videos, &points); err != nil {
			return nil, err
		}
		out = append(out, Point{Date: d, Value: pickMetric(metric, practices, watch, starts, students, videos, points)})
	}
	return out, rows.Err()
}

func pickMetric(metric string, practices, watch, starts, students, videos, points int64) float64 {
	switch metric {
	case "training_time":
		return float64(watch)
	case "starts":
		return float64(starts)
	case "active_students":
		return float64(students)
	case "videos_watched":
		return float64(videos)
	case "points":
		return float64(points)
	case "completion_rate":
		return pct(practices, starts)
	default: // "practices"
		return float64(practices)
	}
}

func pct(num, den int64) float64 {
	if den == 0 {
		return 0
	}
	return float64(num) / float64(den) * 100
}

// ---- students & leaderboard -------------------------------------------------

// StudentRow is one student's training record over the window.
type StudentRow struct {
	StudentID     string               `json:"student_id"`
	Name          string               `json:"name"`
	Squad         *string              `json:"squad"`
	Status        domain.StudentStatus `json:"status"`
	Practices     int64                `json:"practices"`
	VideosWatched int64                `json:"videos_watched"`
	WatchSeconds  int64                `json:"watch_seconds"`
	Points        int64                `json:"points"`
	Starts        int64                `json:"starts"`
	LastActive    *time.Time           `json:"last_active"`
}

var studentSortExpr = map[string]string{
	"points":         "COALESCE(SUM(s.points_earned),0)",
	"practices":      "COALESCE(SUM(s.practices),0)",
	"training_time":  "COALESCE(SUM(s.watch_seconds),0)",
	"videos_watched": "COUNT(DISTINCT s.video_id)",
}

// Leaderboard ranks a club's students over the window. IncludeInactive keeps
// students with no activity in the list (the roster view) instead of dropping
// them (the leaderboard view).
func (r *Repo) Leaderboard(ctx context.Context, clubID string, from, to time.Time, sort, search string, includeInactive bool, limit int) ([]StudentRow, error) {
	orderExpr, ok := studentSortExpr[sort]
	if !ok {
		orderExpr = studentSortExpr["points"]
	}
	args := []any{clubID, from, to}
	i := 4
	where := []string{"st.club_id = $1"}
	if term := strings.TrimSpace(search); term != "" {
		where = append(where, fmt.Sprintf("st.name ILIKE $%d", i))
		args = append(args, "%"+term+"%")
		i++
	}
	having := ""
	if !includeInactive {
		having = " HAVING COALESCE(SUM(s.starts),0) > 0"
	}
	q := `
		SELECT st.id, st.name, st.squad, st.status,
			COALESCE(SUM(s.practices),0), COUNT(DISTINCT s.video_id),
			COALESCE(SUM(s.watch_seconds),0), COALESCE(SUM(s.points_earned),0),
			COALESCE(SUM(s.starts),0), MAX(s.date)
		FROM students st
		LEFT JOIN student_video_stats s
			ON s.student_id = st.id AND s.date >= $2 AND s.date <= $3
		WHERE ` + strings.Join(where, " AND ") + `
		GROUP BY st.id, st.name, st.squad, st.status` + having + `
		ORDER BY ` + orderExpr + ` DESC, st.name ASC
		LIMIT $` + fmt.Sprint(i)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StudentRow{}
	for rows.Next() {
		var row StudentRow
		var status string
		if err := rows.Scan(&row.StudentID, &row.Name, &row.Squad, &status, &row.Practices,
			&row.VideosWatched, &row.WatchSeconds, &row.Points, &row.Starts, &row.LastActive); err != nil {
			return nil, err
		}
		row.Status = domain.StudentStatus(status)
		out = append(out, row)
	}
	return out, rows.Err()
}

// ---- videos -----------------------------------------------------------------

// VideoRow is a ranked training with the labels needed to render it.
type VideoRow struct {
	VideoID       string            `json:"video_id"`
	TitleRU       string            `json:"title_ru"`
	TitleEN       *string           `json:"title_en"`
	SkillLevel    domain.SkillLevel `json:"skill_level"`
	ThumbnailURL  *string           `json:"thumbnail_url"`
	TrainerName   *string           `json:"trainer_name"`
	IsGeneral     bool              `json:"is_general"`
	Starts        int64             `json:"starts"`
	Practices     int64             `json:"practices"`
	WatchSeconds  int64             `json:"watch_seconds"`
	Students      int64             `json:"students"`
	CompletionPct float64           `json:"completion_rate"`
}

var videoSortExpr = map[string]string{
	"practices":       "SUM(s.practices)",
	"training_time":   "SUM(s.watch_seconds)",
	"students":        "COUNT(DISTINCT s.student_id)",
	"completion_rate": "SUM(s.practices)::float / NULLIF(SUM(s.starts),0)",
}

// TopVideos ranks the trainings a club's students actually used.
func (r *Repo) TopVideos(ctx context.Context, s Scope, sort string, from, to time.Time, limit int) ([]VideoRow, error) {
	orderExpr, ok := videoSortExpr[sort]
	if !ok {
		orderExpr = videoSortExpr["practices"]
	}
	whereSQL, args, idx := buildScope(s, from, to, 1)
	args = append(args, limit)
	q := `
		SELECT s.video_id, v.title_ru, v.title_en, v.skill_level, v.thumbnail_url,
			t.name, (v.club_id IS NULL),
			COALESCE(SUM(s.starts),0), COALESCE(SUM(s.practices),0),
			COALESCE(SUM(s.watch_seconds),0), COUNT(DISTINCT s.student_id)
		FROM student_video_stats s
		JOIN videos v ON v.id = s.video_id
		LEFT JOIN trainers t ON t.id = v.trainer_id
		WHERE ` + whereSQL + `
		GROUP BY s.video_id, v.title_ru, v.title_en, v.skill_level, v.thumbnail_url, t.name, v.club_id
		ORDER BY ` + orderExpr + ` DESC NULLS LAST
		LIMIT $` + fmt.Sprint(idx)

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VideoRow{}
	for rows.Next() {
		var row VideoRow
		var level string
		if err := rows.Scan(&row.VideoID, &row.TitleRU, &row.TitleEN, &level, &row.ThumbnailURL,
			&row.TrainerName, &row.IsGeneral, &row.Starts, &row.Practices,
			&row.WatchSeconds, &row.Students); err != nil {
			return nil, err
		}
		row.SkillLevel = domain.SkillLevel(level)
		row.CompletionPct = pct(row.Practices, row.Starts)
		out = append(out, row)
	}
	return out, rows.Err()
}

// VideoClub returns the club that owns a video (empty for the DARF library),
// which is what the ownership check on the deep-dive uses.
func (r *Repo) VideoClub(ctx context.Context, videoID string) (string, error) {
	var clubID *string
	err := r.pool.QueryRow(ctx, `SELECT club_id FROM videos WHERE id = $1`, videoID).Scan(&clubID)
	if err != nil {
		return "", err
	}
	if clubID == nil {
		return "", nil
	}
	return *clubID, nil
}

// RetentionCurve returns the 10-decile retention fractions (0..1) for a video,
// scoped to one club's students when the caller is a club.
func (r *Repo) RetentionCurve(ctx context.Context, s Scope, from, to time.Time) ([]float64, int64, error) {
	whereSQL, args := videoStatsScope(s, from, to)
	rows, err := r.pool.Query(ctx,
		`SELECT retention_buckets, starts FROM daily_video_stats s WHERE `+whereSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	sum := make([]int64, 10)
	var totalStarts int64
	for rows.Next() {
		var buckets []int64
		var starts int64
		if err := rows.Scan(&buckets, &starts); err != nil {
			return nil, 0, err
		}
		totalStarts += starts
		for i := 0; i < 10 && i < len(buckets); i++ {
			sum[i] += buckets[i]
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	curve := make([]float64, 10)
	for i := 0; i < 10; i++ {
		if totalStarts > 0 {
			curve[i] = float64(sum[i]) / float64(totalStarts)
		}
	}
	return curve, totalStarts, nil
}

// RatingDistribution returns counts of ratings 1..5 for a video over a window.
func (r *Repo) RatingDistribution(ctx context.Context, s Scope, from, to time.Time) ([]int64, error) {
	whereSQL, args := videoStatsScope(s, from, to)
	rows, err := r.pool.Query(ctx,
		`SELECT ratings_hist FROM daily_video_stats s WHERE `+whereSQL, args...)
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

// ---- trainers ---------------------------------------------------------------

// TrainerRow is how one trainer's videos performed with the club's students.
type TrainerRow struct {
	TrainerID     string  `json:"trainer_id"`
	Name          string  `json:"name"`
	Title         *string `json:"title"`
	Videos        int64   `json:"videos"`
	Published     int64   `json:"published"`
	Practices     int64   `json:"practices"`
	WatchSeconds  int64   `json:"watch_seconds"`
	Students      int64   `json:"students"`
	CompletionPct float64 `json:"completion_rate"`
	Starts        int64   `json:"starts"`
}

// TrainerStats aggregates a club's own videos by the trainer they credit.
func (r *Repo) TrainerStats(ctx context.Context, clubID string, from, to time.Time) ([]TrainerRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.name, t.title,
			COUNT(DISTINCT v.id),
			COUNT(DISTINCT v.id) FILTER (WHERE v.status = 'published'),
			COALESCE(SUM(s.practices),0), COALESCE(SUM(s.watch_seconds),0),
			COUNT(DISTINCT s.student_id), COALESCE(SUM(s.starts),0)
		FROM trainers t
		LEFT JOIN videos v ON v.trainer_id = t.id AND v.club_id = t.club_id
		LEFT JOIN student_video_stats s
			ON s.video_id = v.id AND s.club_id = t.club_id AND s.date >= $2 AND s.date <= $3
		WHERE t.club_id = $1
		GROUP BY t.id, t.name, t.title
		ORDER BY COALESCE(SUM(s.practices),0) DESC, t.name`,
		clubID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrainerRow{}
	for rows.Next() {
		var row TrainerRow
		if err := rows.Scan(&row.TrainerID, &row.Name, &row.Title, &row.Videos, &row.Published,
			&row.Practices, &row.WatchSeconds, &row.Students, &row.Starts); err != nil {
			return nil, err
		}
		row.CompletionPct = pct(row.Practices, row.Starts)
		out = append(out, row)
	}
	return out, rows.Err()
}

// ---- breakdowns -------------------------------------------------------------

// Bucket is one labelled breakdown row.
type Bucket struct {
	Key          string `json:"key"`
	Practices    int64  `json:"practices"`
	WatchSeconds int64  `json:"watch_seconds"`
	Students     int64  `json:"students"`
}

// ByLevel splits training by difficulty, which tells a club whether its squads
// are working at the right level.
func (r *Repo) ByLevel(ctx context.Context, s Scope, from, to time.Time) ([]Bucket, error) {
	whereSQL, args, _ := buildScope(s, from, to, 1)
	return r.buckets(ctx, `
		SELECT v.skill_level::text,
			COALESCE(SUM(s.practices),0), COALESCE(SUM(s.watch_seconds),0),
			COUNT(DISTINCT s.student_id)
		FROM student_video_stats s
		JOIN videos v ON v.id = s.video_id
		WHERE `+whereSQL+`
		GROUP BY 1 ORDER BY 2 DESC`, args)
}

// BySquad splits training by the club's own groups (U15, first team, …).
func (r *Repo) BySquad(ctx context.Context, s Scope, from, to time.Time) ([]Bucket, error) {
	whereSQL, args, _ := buildScope(s, from, to, 1)
	return r.buckets(ctx, `
		SELECT COALESCE(st.squad, ''),
			COALESCE(SUM(s.practices),0), COALESCE(SUM(s.watch_seconds),0),
			COUNT(DISTINCT s.student_id)
		FROM student_video_stats s
		JOIN students st ON st.id = s.student_id
		WHERE `+whereSQL+`
		GROUP BY 1 ORDER BY 2 DESC`, args)
}

// BySource splits training between the DARF library and the club's own videos.
func (r *Repo) BySource(ctx context.Context, s Scope, from, to time.Time) ([]Bucket, error) {
	whereSQL, args, _ := buildScope(s, from, to, 1)
	return r.buckets(ctx, `
		SELECT CASE WHEN v.club_id IS NULL THEN 'general' ELSE 'club' END,
			COALESCE(SUM(s.practices),0), COALESCE(SUM(s.watch_seconds),0),
			COUNT(DISTINCT s.student_id)
		FROM student_video_stats s
		JOIN videos v ON v.id = s.video_id
		WHERE `+whereSQL+`
		GROUP BY 1 ORDER BY 2 DESC`, args)
}

func (r *Repo) buckets(ctx context.Context, q string, args []any) ([]Bucket, error) {
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bucket{}
	for rows.Next() {
		var b Bucket
		if err := rows.Scan(&b.Key, &b.Practices, &b.WatchSeconds, &b.Students); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ---- platform ---------------------------------------------------------------

// PlatformTotals is the DARF-wide view for staff: how many clubs are live and
// how much training is happening across all of them.
type PlatformTotals struct {
	Clubs          int64 `json:"clubs"`
	ActiveClubs    int64 `json:"active_clubs"`
	PendingClubs   int64 `json:"pending_clubs"`
	Students       int64 `json:"students"`
	ActiveStudents int64 `json:"active_students"`
	CodesIssued    int64 `json:"codes_issued"`
	CodesActive    int64 `json:"codes_active"`
	OpenRequests   int64 `json:"open_requests"`
	PendingOrders  int64 `json:"pending_orders"`
	GeneralVideos  int64 `json:"general_videos"`
	ClubVideos     int64 `json:"club_videos"`
}

func (r *Repo) PlatformTotals(ctx context.Context) (PlatformTotals, error) {
	var t PlatformTotals
	err := r.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM clubs),
			(SELECT count(*) FROM clubs WHERE status = 'active'),
			(SELECT count(*) FROM clubs WHERE status = 'pending'),
			(SELECT count(*) FROM students),
			(SELECT count(*) FROM students WHERE status = 'active'),
			(SELECT count(*) FROM activation_codes),
			(SELECT count(*) FROM activation_codes WHERE status = 'active'),
			(SELECT count(*) FROM training_requests WHERE status IN ('submitted','in_review')),
			(SELECT count(*) FROM qr_orders WHERE status = 'pending'),
			(SELECT count(*) FROM videos WHERE club_id IS NULL),
			(SELECT count(*) FROM videos WHERE club_id IS NOT NULL)`).
		Scan(&t.Clubs, &t.ActiveClubs, &t.PendingClubs, &t.Students, &t.ActiveStudents,
			&t.CodesIssued, &t.CodesActive, &t.OpenRequests, &t.PendingOrders,
			&t.GeneralVideos, &t.ClubVideos)
	return t, err
}
