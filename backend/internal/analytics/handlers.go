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

var overviewMetrics = []string{
	"views", "watch_time", "unique_viewers", "impressions", "completes",
	"likes", "shares", "followers_gained", "completion_rate",
	"avg_watch_percent", "avg_rating", "ctr", "avg_watch_time",
}

type rangeDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
	Days int    `json:"days"`
}

func rangeOf(w Window) rangeDTO {
	return rangeDTO{From: w.From.Format("2006-01-02"), To: w.To.Format("2006-01-02"), Days: w.Days}
}

// scopeFor resolves the analytics scope: instructors are always forced to their
// own id; admins default to platform-wide but may pass ?instructor_id=.
func scopeFor(p auth.Principal, r *http.Request) Scope {
	if p.IsAdmin() {
		if id := r.URL.Query().Get("instructor_id"); id != "" {
			return Scope{InstructorID: id}
		}
		return Scope{}
	}
	return Scope{InstructorID: p.ID}
}

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	h.overview(w, r, scopeFor(p, r))
}

// AdminOverview is platform-wide (no instructor filter).
func (h *Handler) AdminOverview(w http.ResponseWriter, r *http.Request) {
	h.overview(w, r, Scope{})
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request, scope Scope) {
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	cur, err := h.svc.repo.Totals(r.Context(), scope, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var prev Totals
	if win.HasPrev {
		if prev, err = h.svc.repo.Totals(r.Context(), scope, win.PrevFrom, win.PrevTo); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	kpis := make(map[string]KPI, len(overviewMetrics))
	for _, m := range overviewMetrics {
		v := computeScalar(m, cur)
		k := KPI{Value: round2(v)}
		if win.HasPrev {
			pv := computeScalar(m, prev)
			k.Previous = round2(pv)
			k.DeltaPct = deltaPct(v, pv)
		}
		kpis[m] = k
	}
	spark, err := h.svc.repo.Timeseries(r.Context(), scope, "views", AutoInterval(win, ""), win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"range":     rangeOf(win),
		"kpis":      kpis,
		"sparkline": spark,
	})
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
		metric = "views"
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

func (h *Handler) TopVideos(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	limit := httpx.LimitParam(r, 10, 50)
	sort := r.URL.Query().Get("sort")
	rows, err := h.svc.repo.TopVideos(r.Context(), scopeFor(p, r), sort, win.From, win.To, limit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"range": rangeOf(win), "items": rows})
}

func (h *Handler) Audience(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a, err := h.svc.repo.Audience(r.Context(), scopeFor(p, r), win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, map[string]any{"range": rangeOf(win), "audience": a})
}

// VideoDetail is the per-video deep dive: KPIs, retention curve, timeseries.
func (h *Handler) VideoDetail(w http.ResponseWriter, r *http.Request) {
	p := auth.MustPrincipal(r.Context())
	videoID := chi.URLParam(r, "id")

	owner, err := h.svc.repo.VideoOwner(r.Context(), videoID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, r, httpx.ErrNotFound("video not found"))
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	if owner != p.ID && !p.IsAdmin() {
		httpx.WriteError(w, r, httpx.ErrNotFound("video not found"))
		return
	}

	win, err := ParseWindow(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	scope := Scope{VideoID: videoID}
	cur, err := h.svc.repo.Totals(r.Context(), scope, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var prev Totals
	if win.HasPrev {
		if prev, err = h.svc.repo.Totals(r.Context(), scope, win.PrevFrom, win.PrevTo); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	kpis := make(map[string]KPI, len(overviewMetrics))
	for _, m := range overviewMetrics {
		v := computeScalar(m, cur)
		k := KPI{Value: round2(v)}
		if win.HasPrev {
			pv := computeScalar(m, prev)
			k.Previous = round2(pv)
			k.DeltaPct = deltaPct(v, pv)
		}
		kpis[m] = k
	}
	curve, views, err := h.svc.repo.RetentionCurve(r.Context(), videoID, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	interval := AutoInterval(win, r.URL.Query().Get("interval"))
	viewsTS, err := h.svc.repo.Timeseries(r.Context(), scope, "views", interval, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	watchTS, err := h.svc.repo.Timeseries(r.Context(), scope, "watch_time", interval, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ratingDist, err := h.svc.repo.RatingDistribution(r.Context(), videoID, win.From, win.To)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	httpx.JSON(w, r, http.StatusOK, map[string]any{
		"range":               rangeOf(win),
		"video_id":            videoID,
		"kpis":                kpis,
		"retention":           retentionCurveDTO(curve),
		"retention_views":     views,
		"views_timeseries":    viewsTS,
		"watch_timeseries":    watchTS,
		"rating_distribution": ratingDist,
	})
}

type retentionPoint struct {
	Decile    int     `json:"decile"`  // 0,10,20,...,90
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
	case "views":
		return float64(t.Views)
	case "watch_time":
		return float64(t.WatchSeconds)
	case "unique_viewers":
		return float64(t.UniqueViewers)
	case "impressions":
		return float64(t.Impressions)
	case "completes":
		return float64(t.Completes)
	case "likes":
		return float64(t.Likes)
	case "shares":
		return float64(t.Shares)
	case "followers_gained":
		return float64(t.FollowsGained)
	case "completion_rate":
		return pct(t.Completes, t.Views)
	case "avg_watch_percent":
		return pct(t.WatchSeconds, t.WeightedDurationViews)
	case "avg_rating":
		if t.RatingsCount == 0 {
			return 0
		}
		return float64(t.RatingsSum) / float64(t.RatingsCount)
	case "ctr":
		return pct(t.Views, t.Impressions)
	case "avg_watch_time":
		if t.Views == 0 {
			return 0
		}
		return float64(t.WatchSeconds) / float64(t.Views)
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
