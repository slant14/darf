package analytics

import (
	"context"
	"net/http"
	"time"

	"github.com/darf/portal/internal/httpx"
)

// Service wraps the repo with ingestion orchestration and range parsing.
type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service { return &Service{repo: repo} }

func (s *Service) Repo() *Repo { return s.repo }

// Ingest appends a batch and recomputes every affected rollup cell, so a club
// dashboard is correct the moment the app finishes syncing.
func (s *Service) Ingest(ctx context.Context, b Batch) (int, error) {
	accepted, videoDays, studentDays, err := s.repo.InsertEvents(ctx, b)
	if err != nil {
		return 0, err
	}
	for _, k := range videoDays {
		if err := s.repo.RecomputeVideoDay(ctx, k); err != nil {
			return accepted, err
		}
	}
	for _, k := range studentDays {
		if err := s.repo.RecomputeStudentDay(ctx, k); err != nil {
			return accepted, err
		}
	}
	return accepted, nil
}

// Window is a resolved analytics time window with its comparison window.
type Window struct {
	From     time.Time
	To       time.Time
	PrevFrom time.Time
	PrevTo   time.Time
	HasPrev  bool
	Days     int
}

// ParseWindow resolves ?range=7d|28d|90d|all (or ?from&to) into date bounds plus
// the equal-length previous window used for deltas.
func ParseWindow(r *http.Request) (Window, error) {
	today := utcDate(time.Now())
	q := r.URL.Query()

	if fromStr := q.Get("from"); fromStr != "" {
		from, err := parseDate(fromStr)
		if err != nil {
			return Window{}, httpx.ErrValidation("invalid 'from' date")
		}
		to := today
		if toStr := q.Get("to"); toStr != "" {
			to, err = parseDate(toStr)
			if err != nil {
				return Window{}, httpx.ErrValidation("invalid 'to' date")
			}
		}
		if to.Before(from) {
			return Window{}, httpx.ErrValidation("'to' must be on or after 'from'")
		}
		days := int(to.Sub(from).Hours()/24) + 1
		return withPrev(from, to, days), nil
	}

	days := 28
	switch q.Get("range") {
	case "7d":
		days = 7
	case "90d":
		days = 90
	case "all":
		from := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		return Window{From: from, To: today, HasPrev: false, Days: int(today.Sub(from).Hours() / 24)}, nil
	case "", "28d":
		days = 28
	default:
		return Window{}, httpx.ErrValidation("range must be one of 7d, 28d, 90d, all")
	}
	from := today.AddDate(0, 0, -(days - 1))
	return withPrev(from, today, days), nil
}

func withPrev(from, to time.Time, days int) Window {
	prevTo := from.AddDate(0, 0, -1)
	prevFrom := prevTo.AddDate(0, 0, -(days - 1))
	return Window{From: from, To: to, PrevFrom: prevFrom, PrevTo: prevTo, HasPrev: true, Days: days}
}

// AutoInterval picks day/week/month based on window length unless overridden.
func AutoInterval(w Window, override string) string {
	switch override {
	case "day", "week", "month":
		return override
	}
	switch {
	case w.Days <= 45:
		return "day"
	case w.Days <= 180:
		return "week"
	default:
		return "month"
	}
}

func parseDate(s string) (time.Time, error) {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, err
	}
	return utcDate(t), nil
}
