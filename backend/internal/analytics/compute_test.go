package analytics

import (
	"testing"

	"github.com/darf/portal/internal/domain"
)

// ev is a terse helper for building the raw events a day's rollup is computed
// from. Zero-valued optional fields stay nil, matching what ingest stores.
func ev(user string, t domain.EventType, opts ...func(*rawEvent)) rawEvent {
	e := rawEvent{AppUserID: user, Type: t}
	for _, o := range opts {
		o(&e)
	}
	return e
}

func pos(v int) func(*rawEvent)     { return func(e *rawEvent) { e.PositionSeconds = &v } }
func watch(v int) func(*rawEvent)   { return func(e *rawEvent) { e.WatchSeconds = &v } }
func value(v int) func(*rawEvent)   { return func(e *rawEvent) { e.Value = &v } }
func session(s string) func(*rawEvent) {
	return func(e *rawEvent) { e.SessionID = &s }
}

func TestComputeDailyStatsCounters(t *testing.T) {
	got := ComputeDailyStats(100, []rawEvent{
		ev("u1", domain.EventImpression),
		ev("u2", domain.EventImpression),
		ev("u1", domain.EventViewStart, session("s1")),
		ev("u2", domain.EventViewStart, session("s2")),
		ev("u1", domain.EventViewStart, session("s3")), // same viewer, second session
		ev("u1", domain.EventProgress, session("s1"), pos(50), watch(50)),
		ev("u1", domain.EventViewComplete, session("s1"), pos(100)),
		ev("u2", domain.EventLike),
		ev("u2", domain.EventShare),
		ev("u2", domain.EventFollow),
	})

	if got.Impressions != 2 {
		t.Errorf("impressions = %d, want 2", got.Impressions)
	}
	if got.Views != 3 {
		t.Errorf("views = %d, want 3", got.Views)
	}
	// Unique viewers counts distinct app_user_id, not distinct sessions.
	if got.UniqueViewers != 2 {
		t.Errorf("unique viewers = %d, want 2", got.UniqueViewers)
	}
	if got.Completes != 1 {
		t.Errorf("completes = %d, want 1", got.Completes)
	}
	if got.TotalWatchSeconds != 50 {
		t.Errorf("watch seconds = %d, want 50", got.TotalWatchSeconds)
	}
	if got.Likes != 1 || got.Shares != 1 || got.FollowsGained != 1 {
		t.Errorf("engagement = likes %d, shares %d, follows %d; want 1/1/1",
			got.Likes, got.Shares, got.FollowsGained)
	}
}

func TestComputeDailyStatsUnlikeDecrementsLikes(t *testing.T) {
	got := ComputeDailyStats(60, []rawEvent{
		ev("u1", domain.EventLike),
		ev("u2", domain.EventLike),
		ev("u1", domain.EventUnlike),
	})
	if got.Likes != 1 {
		t.Errorf("likes = %d, want 1 (two likes minus one unlike)", got.Likes)
	}
}

func TestComputeDailyStatsRatings(t *testing.T) {
	got := ComputeDailyStats(60, []rawEvent{
		ev("u1", domain.EventRating, value(5)),
		ev("u2", domain.EventRating, value(4)),
		ev("u3", domain.EventRating, value(4)),
		ev("u4", domain.EventRating, value(0)), // out of range, ignored
		ev("u5", domain.EventRating, value(6)), // out of range, ignored
		ev("u6", domain.EventRating),           // no value, ignored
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
	// Three sessions reaching 100%, 50% and 10% of a 100-second lesson.
	got := ComputeDailyStats(100, []rawEvent{
		ev("u1", domain.EventViewStart, session("s1")),
		ev("u1", domain.EventProgress, session("s1"), pos(100), watch(100)),
		ev("u2", domain.EventViewStart, session("s2")),
		ev("u2", domain.EventProgress, session("s2"), pos(50), watch(50)),
		ev("u3", domain.EventViewStart, session("s3")),
		ev("u3", domain.EventProgress, session("s3"), pos(10), watch(10)),
	})

	// Decile 0 must equal the number of started sessions: the curve starts at 100%.
	if got.Retention[0] != 3 {
		t.Errorf("retention[0] = %d, want 3 (every started session)", got.Retention[0])
	}
	// Decile d is the d*10% mark, and a session is counted there if it reached
	// at least that far: s3 (10%) reaches decile 1, s2 (50%) reaches decile 5,
	// and s1 (100%) is clamped into the last bucket.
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
	// reached the end, otherwise completions would dent the retention curve.
	got := ComputeDailyStats(100, []rawEvent{
		ev("u1", domain.EventViewStart, session("s1")),
		ev("u1", domain.EventViewComplete, session("s1")),
	})
	if got.Retention[9] != 1 {
		t.Errorf("retention[9] = %d, want 1 for a completed session", got.Retention[9])
	}
}

func TestComputeDailyStatsSessionlessEventsGroupByUser(t *testing.T) {
	// Older clients may omit session_id; events then group by app_user_id.
	got := ComputeDailyStats(100, []rawEvent{
		ev("u1", domain.EventViewStart),
		ev("u1", domain.EventProgress, pos(80), watch(80)),
	})
	if got.Retention[0] != 1 || got.Retention[8] != 1 || got.Retention[9] != 0 {
		t.Errorf("retention = %v, want a single session reaching the 80%% decile", got.Retention)
	}
}

func TestComputeDailyStatsIgnoresUnstartedSessions(t *testing.T) {
	// Progress without a view_start is not a view and must not enter retention.
	got := ComputeDailyStats(100, []rawEvent{
		ev("u1", domain.EventProgress, session("s1"), pos(90), watch(90)),
	})
	if got.Views != 0 {
		t.Errorf("views = %d, want 0", got.Views)
	}
	if got.Retention[0] != 0 {
		t.Errorf("retention[0] = %d, want 0", got.Retention[0])
	}
	// Watch time is still real time spent and is counted.
	if got.TotalWatchSeconds != 90 {
		t.Errorf("watch seconds = %d, want 90", got.TotalWatchSeconds)
	}
}

func TestComputeDailyStatsZeroDurationDoesNotDivideByZero(t *testing.T) {
	got := ComputeDailyStats(0, []rawEvent{
		ev("u1", domain.EventViewStart, session("s1")),
		ev("u1", domain.EventProgress, session("s1"), pos(30), watch(30)),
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
		ev("u1", domain.EventViewStart, session("s1")),
		ev("u1", domain.EventProgress, session("s1"), pos(5000), watch(100)),
	})
	if got.Retention[9] != 1 {
		t.Errorf("retention[9] = %d, want 1", got.Retention[9])
	}
}
