package analytics

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/darf/portal/internal/auth"
	"github.com/darf/portal/internal/httpx"
)

// Handler serves the analytics read endpoints.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// KPI is a metric value with its previous-window comparison.
type KPI struct {
	Value    float64  `json:"value"`
	Previous float64  `json:"previous"`
	DeltaPct *float64 `json:"delta_pct"`
}

// overviewMetrics is deliberately short. Every number here answers a question a
// club actually asks — are they training, how much, how many of them, and do
// they finish what they start — rather than filling a dashboard.
var overviewMetrics = []string{
	"practices", "training_time", "active_students", "videos_watched",
	"starts", "completion_rate", "avg_practices_per_student", "avg_session_time",
	"points", "avg_rating",
}

type rangeDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
	Days int    `json:"days"`
}

func rangeOf(w Window) rangeDTO {
	return rangeDTO{From: w.From.Format("2006-01-02"), To: w.To.Format("2006-01-02"), Days: w.Days}
}

// scopeFor resolves the analytics scope: a club account is always pinned to its
// own club; DARF staff may pass ?club_id= and otherwise see the platform.
func scopeFor(p auth.Principal, r *http.Request) Scope {
	if p.IsAdmin() {
		return Scope{ClubID: r.URL.Query().Get("club_id")}
	}
	return Scope{ClubID: p.ClubID}
}

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	scope := scopeFor(p, r)
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	kpis, err := h.kpis(r, scope, win)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	spark, err := h.svc.repo.Timeseries(r.Context(), scope, "practices", AutoInterval(win, ""), win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var roster int64
	if scope.ClubID != "" {
		if roster, err = h.svc.repo.RosterSize(r.Context(), scope.ClubID); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"range":       rangeOf(win),
		"kpis":        kpis,
		"sparkline":   spark,
		"roster_size": roster,
	})
}

// kpis computes every headline metric plus its previous-window comparison.
func (h *Handler) kpis(r *http.Request, scope Scope, win Window) (map[string]KPI, error) {
	cur, err := h.svc.repo.Totals(r.Context(), scope, win.From, win.To)
	if err != nil {
		return nil, err
	}
	var prev Totals
	if win.HasPrev {
		if prev, err = h.svc.repo.Totals(r.Context(), scope, win.PrevFrom, win.PrevTo); err != nil {
			return nil, err
		}
	}
	out := make(map[string]KPI, len(overviewMetrics))
	for _, m := range overviewMetrics {
		v := computeScalar(m, cur)
		k := KPI{Value: round2(v)}
		if win.HasPrev {
			pv := computeScalar(m, prev)
			k.Previous = round2(pv)
			k.DeltaPct = deltaPct(v, pv)
		}
		out[m] = k
	}
	return out, nil
}

func (h *Handler) Timeseries(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	metric := r.URL.Query().Get("metric")
	if metric == "" {
		metric = "practices"
	}
	interval := AutoInterval(win, r.URL.Query().Get("interval"))
	points, err := h.svc.repo.Timeseries(r.Context(), scopeFor(p, r), metric, interval, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"range": rangeOf(win), "metric": metric, "interval": interval, "points": points,
	})
}

// Leaderboard ranks the club's students. It doubles as the students table when
// ?include_inactive=true, so both screens read the same numbers.
func (h *Handler) Leaderboard(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	scope := scopeFor(p, r)
	if scope.ClubID == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("club_id is required"))
		return
	}
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	limit := httpx.LimitParam(r, 20, 200)
	rows, err := h.svc.repo.Leaderboard(r.Context(), scope.ClubID, win.From, win.To,
		r.URL.Query().Get("sort"), r.URL.Query().Get("search"),
		r.URL.Query().Get("include_inactive") == "true", limit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"range": rangeOf(win), "items": rows})
}

func (h *Handler) TopVideos(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	limit := httpx.LimitParam(r, 10, 50)
	rows, err := h.svc.repo.TopVideos(r.Context(), scopeFor(p, r), r.URL.Query().Get("sort"),
		win.From, win.To, limit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"range": rangeOf(win), "items": rows})
}

// Trainers reports how each of the club's trainers performs with its students.
func (h *Handler) Trainers(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	scope := scopeFor(p, r)
	if scope.ClubID == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("club_id is required"))
		return
	}
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	rows, err := h.svc.repo.TrainerStats(r.Context(), scope.ClubID, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"range": rangeOf(win), "items": rows})
}

// Breakdowns splits training by level, squad and content source.
func (h *Handler) Breakdowns(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	scope := scopeFor(p, r)
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	level, err := h.svc.repo.ByLevel(r.Context(), scope, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	squad, err := h.svc.repo.BySquad(r.Context(), scope, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	source, err := h.svc.repo.BySource(r.Context(), scope, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"range": rangeOf(win),
		"level": level, "squad": squad, "source": source,
	})
}

// StudentDetail is one student's training record: KPIs, activity over time and
// the trainings they actually did.
func (h *Handler) StudentDetail(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	scope := scopeFor(p, r)
	scope.StudentID = chi.URLParam(r, "id")
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	kpis, err := h.kpis(r, scope, win)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	interval := AutoInterval(win, r.URL.Query().Get("interval"))
	series, err := h.svc.repo.Timeseries(r.Context(), scope, "practices", interval, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	videos, err := h.svc.repo.TopVideos(r.Context(), scope, "practices", win.From, win.To, 10)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	levels, err := h.svc.repo.ByLevel(r.Context(), scope, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"range": rangeOf(win), "student_id": scope.StudentID, "kpis": kpis,
		"interval": interval, "practices_timeseries": series,
		"top_videos": videos, "level": levels,
	})
}

// VideoDetail is the per-video deep dive: KPIs, the retention curve and how
// students rated it.
func (h *Handler) VideoDetail(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	videoID := chi.URLParam(r, "id")

	owner, err := h.svc.repo.VideoClub(r.Context(), videoID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, r, httpx.ErrNotFound("video not found"))
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	// A club may open its own uploads and any general DARF training (which it
	// sees through its own students' numbers), but never another club's video.
	if !p.IsAdmin() && owner != "" && owner != p.ClubID {
		httpx.WriteError(w, r, httpx.ErrNotFound("video not found"))
		return
	}

	scope := scopeFor(p, r)
	scope.VideoID = videoID
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	kpis, err := h.kpis(r, scope, win)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	curve, starts, err := h.svc.repo.RetentionCurve(r.Context(), scope, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	interval := AutoInterval(win, r.URL.Query().Get("interval"))
	practices, err := h.svc.repo.Timeseries(r.Context(), scope, "practices", interval, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	watch, err := h.svc.repo.Timeseries(r.Context(), scope, "training_time", interval, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ratings, err := h.svc.repo.RatingDistribution(r.Context(), scope, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"range":                rangeOf(win),
		"video_id":             videoID,
		"kpis":                 kpis,
		"retention":            retentionCurveDTO(curve),
		"retention_starts":     starts,
		"practices_timeseries": practices,
		"watch_timeseries":     watch,
		"rating_distribution":  ratings,
	})
}

// AdminOverview is the platform view for DARF staff.
func (h *Handler) AdminOverview(w http.ResponseWriter, r *http.Request) {
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	scope := Scope{ClubID: r.URL.Query().Get("club_id")}
	kpis, err := h.kpis(r, scope, win)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	totals, err := h.svc.repo.PlatformTotals(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	spark, err := h.svc.repo.Timeseries(r.Context(), scope, "practices", AutoInterval(win, ""), win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"range": rangeOf(win), "kpis": kpis, "platform": totals, "sparkline": spark,
	})
}

type retentionPoint struct {
	Decile    int     `json:"decile"`    // 0,10,20,...,90
	Retention float64 `json:"retention"` // 0..1
}

func retentionCurveDTO(curve []float64) []retentionPoint {
	out := make([]retentionPoint, 0, len(curve))
	for i, v := range curve {
		out = append(out, retentionPoint{Decile: i * 10, Retention: round4(v)})
	}
	return out
}

// ---- derived metric helpers -------------------------------------------------

func computeScalar(name string, t Totals) float64 {
	switch name {
	case "practices":
		return float64(t.Practices)
	case "training_time":
		return float64(t.WatchSeconds)
	case "active_students":
		return float64(t.ActiveStudents)
	case "videos_watched":
		return float64(t.VideosWatched)
	case "starts":
		return float64(t.Starts)
	case "points":
		return float64(t.Points)
	case "completion_rate":
		return pct(t.Practices, t.Starts)
	case "avg_practices_per_student":
		if t.ActiveStudents == 0 {
			return 0
		}
		return float64(t.Practices) / float64(t.ActiveStudents)
	case "avg_session_time":
		if t.Starts == 0 {
			return 0
		}
		return float64(t.WatchSeconds) / float64(t.Starts)
	case "avg_rating":
		if t.RatingsCount == 0 {
			return 0
		}
		return float64(t.RatingsSum) / float64(t.RatingsCount)
	}
	return 0
}

func deltaPct(cur, prev float64) *float64 {
	if prev == 0 {
		return nil
	}
	d := (cur - prev) / prev * 100
	d = round2(d)
	return &d
}

func round2(f float64) float64 { return float64(int64(f*100+sign(f)*0.5)) / 100 }
func round4(f float64) float64 { return float64(int64(f*10000+sign(f)*0.5)) / 10000 }
func sign(f float64) float64 {
	if f < 0 {
		return -1
	}
	return 1
}
