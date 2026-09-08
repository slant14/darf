package analytics

import (
	"net/http/httptest"
	"testing"
	"time"
)

func windowFor(t *testing.T, query string) Window {
	t.Helper()
	r := httptest.NewRequest("GET", "/analytics/overview?"+query, nil)
	w, err := ParseWindow(r)
	if err != nil {
		t.Fatalf("ParseWindow(%q) returned error: %v", query, err)
	}
	return w
}

func TestParseWindowDefaultsTo28Days(t *testing.T) {
	w := windowFor(t, "")
	if w.Days != 28 {
		t.Errorf("days = %d, want 28 (the documented default)", w.Days)
	}
	if !w.HasPrev {
		t.Error("default window should carry a comparison window")
	}
	// The previous window is equal-length and ends the day before this one starts.
	if got := w.To.Sub(w.From); got != 27*24*time.Hour {
		t.Errorf("window span = %v, want 27 days between bounds", got)
	}
	if !w.PrevTo.Equal(w.From.AddDate(0, 0, -1)) {
		t.Errorf("prev window ends %v, want %v", w.PrevTo, w.From.AddDate(0, 0, -1))
	}
	if got := w.PrevTo.Sub(w.PrevFrom); got != 27*24*time.Hour {
		t.Errorf("prev span = %v, want the same length as the current window", got)
	}
}

func TestParseWindowNamedRanges(t *testing.T) {
	for _, tc := range []struct {
		query, name string
		days        int
	}{
		{"range=7d", "7d", 7},
		{"range=28d", "28d", 28},
		{"range=90d", "90d", 90},
	} {
		if w := windowFor(t, tc.query); w.Days != tc.days {
			t.Errorf("range %s: days = %d, want %d", tc.name, w.Days, tc.days)
		}
	}
}

func TestParseWindowAllHasNoComparison(t *testing.T) {
	w := windowFor(t, "range=all")
	if w.HasPrev {
		t.Error("range=all must not report a previous window: there is nothing before it")
	}
}

func TestParseWindowExplicitDates(t *testing.T) {
	w := windowFor(t, "from=2026-01-01&to=2026-01-10")
	if w.Days != 10 {
		t.Errorf("days = %d, want 10 (inclusive of both bounds)", w.Days)
	}
	if w.From.Format("2006-01-02") != "2026-01-01" || w.To.Format("2006-01-02") != "2026-01-10" {
		t.Errorf("bounds = %s..%s, want 2026-01-01..2026-01-10",
			w.From.Format("2006-01-02"), w.To.Format("2006-01-02"))
	}
}

func TestParseWindowRejectsBadInput(t *testing.T) {
	for _, query := range []string{
		"range=42d",                     // not one of the allowed ranges
		"from=not-a-date",               // unparseable
		"from=2026-02-01&to=nope",       // unparseable end
		"from=2026-02-10&to=2026-02-01", // inverted range
	} {
		r := httptest.NewRequest("GET", "/analytics/overview?"+query, nil)
		if _, err := ParseWindow(r); err == nil {
			t.Errorf("ParseWindow(%q) accepted invalid input", query)
		}
	}
}

func TestAutoIntervalWidensWithTheWindow(t *testing.T) {
	for _, tc := range []struct {
		days int
		want string
	}{
		{7, "day"}, {28, "day"}, {45, "day"},
		{46, "week"}, {180, "week"},
		{181, "month"}, {400, "month"},
	} {
		if got := AutoInterval(Window{Days: tc.days}, ""); got != tc.want {
			t.Errorf("AutoInterval(%d days) = %q, want %q", tc.days, got, tc.want)
		}
	}
}

func TestAutoIntervalHonoursValidOverride(t *testing.T) {
	w := Window{Days: 7}
	for _, override := range []string{"day", "week", "month"} {
		if got := AutoInterval(w, override); got != override {
			t.Errorf("AutoInterval override %q = %q, want it respected", override, got)
		}
	}
	// An unrecognised override must fall back rather than reach SQL verbatim.
	if got := AutoInterval(w, "'; DROP TABLE videos; --"); got != "day" {
		t.Errorf("unknown override = %q, want the computed default 'day'", got)
	}
}
