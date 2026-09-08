package analytics

import (
	"testing"

	"github.com/darf/portal/internal/domain"
)

// ev is a terse helper for building the raw events a day's rollup is computed
// from. Zero-valued optional fields stay nil, matching what ingest stores.
func ev(student string, t domain.EventType, opts ...func(*rawEvent)) rawEvent {
	id := student
	e := rawEvent{AppUserID: student, StudentID: &id, Type: t}
	for _, o := range opts {
		o(&e)
	}
	return e
}

func pos(v int) func(*rawEvent)   { return func(e *rawEvent) { e.PositionSeconds = &v } }
func watch(v int) func(*rawEvent) { return func(e *rawEvent) { e.WatchSeconds = &v } }
func value(v int) func(*rawEvent) { return func(e *rawEvent) { e.Value = &v } }
func session(s string) func(*rawEvent) {
	return func(e *rawEvent) { e.SessionID = &s }
}

func TestComputeDailyStatsCounters(t *testing.T) {
	got := ComputeDailyStats(100, []rawEvent{
		ev("s1", domain.EventViewStart, session("a")),
		ev("s2", domain.EventViewStart, session("b")),
		ev("s1", domain.EventViewStart, session("c")), // same student, second session
		ev("s1", domain.EventProgress, session("a"), pos(50), watch(50)),
		ev("s1", domain.EventViewComplete, session("a"), pos(100)),
	})

	if got.Starts != 3 {
		t.Errorf("starts = %d, want 3", got.Starts)
	}
	// Unique students counts people, not sessions: one student training twice
	// in a day is still one student.
	if got.UniqueStudents != 2 {
		t.Errorf("unique students = %d, want 2", got.UniqueStudents)
	}
	if got.Completes != 1 {
		t.Errorf("completes = %d, want 1", got.Completes)
	}
	if got.WatchSeconds != 50 {
		t.Errorf("watch seconds = %d, want 50", got.WatchSeconds)
	}
}

func TestComputeDailyStatsRatings(t *testing.T) {
	got := ComputeDailyStats(60, []rawEvent{
		ev("s1", domain.EventRating, value(5)),
		ev("s2", domain.EventRating, value(4)),
		ev("s3", domain.EventRating, value(4)),
		ev("s4", domain.EventRating, value(0)), // out of range, ignored
		ev("s5", domain.EventRating, value(6)), // out of range, ignored
		ev("s6", domain.EventRating),           // no value, ignored
	})

	if got.RatingsCount != 3 {
		t.Fatalf("ratings count = %d, want 3", got.RatingsCount)
	}
	if got.RatingsSum != 13 {
		t.Errorf("ratings sum = %d, want 13", got.RatingsSum)
	}
	want := [5]int{0, 0, 0, 2, 1} // two 4-star, one 5-star
	if got.RatingsHist != want {
		t.Errorf("ratings histogram = %v, want %v", got.RatingsHist, want)
	}
}

func TestComputeDailyStatsRetentionIsMonotonic(t *testing.T) {
	// Three sessions reaching 100%, 50% and 10% of a 100-second training.
	got := ComputeDailyStats(100, []rawEvent{
		ev("s1", domain.EventViewStart, session("a")),
		ev("s1", domain.EventProgress, session("a"), pos(100), watch(100)),
		ev("s2", domain.EventViewStart, session("b")),
		ev("s2", domain.EventProgress, session("b"), pos(50), watch(50)),
		ev("s3", domain.EventViewStart, session("c")),
		ev("s3", domain.EventProgress, session("c"), pos(10), watch(10)),
	})

	// Decile 0 must equal the number of started sessions: the curve starts at 100%.
	if got.Retention[0] != 3 {
		t.Errorf("retention[0] = %d, want 3 (every started session)", got.Retention[0])
	}
	want := [10]int{3, 3, 2, 2, 2, 2, 1, 1, 1, 1}
	if got.Retention != want {
		t.Errorf("retention = %v, want %v", got.Retention, want)
	}
	for d := 1; d < len(got.Retention); d++ {
		if got.Retention[d] > got.Retention[d-1] {
			t.Fatalf("retention rose at decile %d: %v", d, got.Retention)
		}
	}
}

func TestComputeDailyStatsCompleteImpliesFullRetention(t *testing.T) {
	// A view_complete without a matching progress ping still counts as having
	// reached the end, otherwise finishing a drill would dent the curve.
	got := ComputeDailyStats(100, []rawEvent{
		ev("s1", domain.EventViewStart, session("a")),
		ev("s1", domain.EventViewComplete, session("a")),
	})
	if got.Retention[9] != 1 {
		t.Errorf("retention[9] = %d, want 1 for a completed session", got.Retention[9])
	}
}

func TestComputeDailyStatsSessionlessEventsGroupByStudent(t *testing.T) {
	// Older clients may omit session_id; events then group by the student.
	got := ComputeDailyStats(100, []rawEvent{
		ev("s1", domain.EventViewStart),
		ev("s1", domain.EventProgress, pos(80), watch(80)),
	})
	if got.Retention[0] != 1 || got.Retention[8] != 1 || got.Retention[9] != 0 {
		t.Errorf("retention = %v, want a single session reaching the 80%% decile", got.Retention)
	}
}

func TestComputeDailyStatsUnlinkedDeviceStillCounts(t *testing.T) {
	// A device that has not been activated has no student; the event is kept and
	// identified by its app user id so the totals stay honest.
	anon := rawEvent{AppUserID: "device-7", Type: domain.EventViewStart}
	got := ComputeDailyStats(100, []rawEvent{anon, anon})
	if got.Starts != 2 {
		t.Errorf("starts = %d, want 2", got.Starts)
	}
	if got.UniqueStudents != 1 {
		t.Errorf("unique = %d, want 1 (one unlinked device)", got.UniqueStudents)
	}
}

func TestComputeDailyStatsIgnoresUnstartedSessions(t *testing.T) {
	// Progress without a view_start is not a training session and must not enter
	// retention; the seconds spent are still real and are counted.
	got := ComputeDailyStats(100, []rawEvent{
		ev("s1", domain.EventProgress, session("a"), pos(90), watch(90)),
	})
	if got.Starts != 0 {
		t.Errorf("starts = %d, want 0", got.Starts)
	}
	if got.Retention[0] != 0 {
		t.Errorf("retention[0] = %d, want 0", got.Retention[0])
	}
	if got.WatchSeconds != 90 {
		t.Errorf("watch seconds = %d, want 90", got.WatchSeconds)
	}
}

func TestComputeDailyStatsZeroDurationDoesNotDivideByZero(t *testing.T) {
	got := ComputeDailyStats(0, []rawEvent{
		ev("s1", domain.EventViewStart, session("a")),
		ev("s1", domain.EventProgress, session("a"), pos(30), watch(30)),
	})
	if got.Retention[0] != 1 {
		t.Errorf("retention[0] = %d, want 1", got.Retention[0])
	}
	for d := 1; d < 10; d++ {
		if got.Retention[d] != 0 {
			t.Fatalf("retention[%d] = %d, want 0 when duration is unknown", d, got.Retention[d])
		}
	}
}

func TestComputeDailyStatsPositionBeyondDurationClamps(t *testing.T) {
	// A client reporting a position past the end must not overflow the buckets.
	got := ComputeDailyStats(100, []rawEvent{
		ev("s1", domain.EventViewStart, session("a")),
		ev("s1", domain.EventProgress, session("a"), pos(5000), watch(100)),
	})
	if got.Retention[9] != 1 {
		t.Errorf("retention[9] = %d, want 1", got.Retention[9])
	}
}

func TestComputeScalarDerivedMetrics(t *testing.T) {
	totals := Totals{
		Starts: 200, Practices: 150, WatchSeconds: 36000, Points: 4500,
		ActiveStudents: 25, VideosWatched: 12, RatingsCount: 20, RatingsSum: 88,
	}
	cases := []struct {
		metric string
		want   float64
	}{
		{"practices", 150},
		{"training_time", 36000},
		{"active_students", 25},
		{"videos_watched", 12},
		{"starts", 200},
		{"points", 4500},
		{"completion_rate", 75},
		{"avg_practices_per_student", 6},
		{"avg_session_time", 180},
		{"avg_rating", 4.4},
	}
	for _, c := range cases {
		if got := computeScalar(c.metric, totals); got != c.want {
			t.Errorf("computeScalar(%q) = %v, want %v", c.metric, got, c.want)
		}
	}
	// Empty windows must not divide by zero.
	for _, m := range []string{"completion_rate", "avg_practices_per_student", "avg_session_time", "avg_rating"} {
		if got := computeScalar(m, Totals{}); got != 0 {
			t.Errorf("computeScalar(%q) on an empty window = %v, want 0", m, got)
		}
	}
}
