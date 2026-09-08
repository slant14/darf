// Package analytics owns event ingestion, the daily rollups, and every
// analytics read query. Reads hit the rollup tables (daily_video_stats,
// student_video_stats) and never scan raw analytics_events.
package analytics

import (
	"time"

	"github.com/darf/portal/internal/domain"
)

// Batch is a decoded ingestion batch from the mobile app. StudentID and ClubID
// are resolved at the API boundary from the app user id, so the rollups can
// attribute training to the right club without a join at read time.
type Batch struct {
	AppUserID string
	StudentID *string
	ClubID    *string
	Events    []BatchEvent
}

type BatchEvent struct {
	VideoID         string
	Type            domain.EventType
	SessionID       *string
	PositionSeconds *int
	WatchSeconds    *int
	Value           *int
	ClientEventID   *string
	OccurredAt      time.Time
}

// rawEvent is the projection read back from analytics_events for a recompute.
type rawEvent struct {
	AppUserID       string
	StudentID       *string
	Type            domain.EventType
	PositionSeconds *int
	WatchSeconds    *int
	Value           *int
	SessionID       *string
}

// DailyStats is the computed rollup for one (video, club, date).
type DailyStats struct {
	Starts         int
	Completes      int
	UniqueStudents int
	WatchSeconds   int64
	RatingsCount   int
	RatingsSum     int
	RatingsHist    [5]int  // counts of ratings 1..5
	Retention      [10]int // students still watching at each 10% decile
}

// ComputeDailyStats derives a day's rollup for one video from its raw events.
// It is pure and deterministic so the rollup maths can be unit-tested directly.
//
// Retention: for each training session (grouped by session_id, else the student)
// that contains a view_start, the furthest position reached maps to a decile;
// the student counts as "present" at that decile and every earlier one. So
// Retention[0] equals the number of started sessions (100% at 0%).
func ComputeDailyStats(durationSeconds int, events []rawEvent) DailyStats {
	var s DailyStats
	unique := make(map[string]struct{})

	type sessionState struct {
		started   bool
		completed bool
		maxPos    int
	}
	sessions := make(map[string]*sessionState)
	getSession := func(e rawEvent) *sessionState {
		key := "u:" + identity(e)
		if e.SessionID != nil && *e.SessionID != "" {
			key = "s:" + *e.SessionID
		}
		ss := sessions[key]
		if ss == nil {
			ss = &sessionState{}
			sessions[key] = ss
		}
		return ss
	}

	for _, e := range events {
		switch e.Type {
		case domain.EventViewStart:
			s.Starts++
			unique[identity(e)] = struct{}{}
			getSession(e).started = true
		case domain.EventProgress:
			if e.WatchSeconds != nil {
				s.WatchSeconds += int64(*e.WatchSeconds)
			}
			if e.PositionSeconds != nil {
				ss := getSession(e)
				if *e.PositionSeconds > ss.maxPos {
					ss.maxPos = *e.PositionSeconds
				}
			}
		case domain.EventViewComplete:
			s.Completes++
			if e.WatchSeconds != nil {
				s.WatchSeconds += int64(*e.WatchSeconds)
			}
			ss := getSession(e)
			ss.completed = true
			if e.PositionSeconds != nil && *e.PositionSeconds > ss.maxPos {
				ss.maxPos = *e.PositionSeconds
			}
		case domain.EventRating:
			if e.Value != nil && *e.Value >= 1 && *e.Value <= 5 {
				s.RatingsCount++
				s.RatingsSum += *e.Value
				s.RatingsHist[*e.Value-1]++
			}
		}
	}
	s.UniqueStudents = len(unique)

	for _, ss := range sessions {
		if !ss.started {
			continue
		}
		maxPos := ss.maxPos
		if ss.completed && durationSeconds > 0 && maxPos < durationSeconds {
			maxPos = durationSeconds
		}
		reached := 0
		if durationSeconds > 0 {
			percent := float64(maxPos) / float64(durationSeconds)
			if percent > 1 {
				percent = 1
			}
			reached = int(percent * 10)
			if reached > 9 {
				reached = 9
			}
		}
		for d := 0; d <= reached; d++ {
			s.Retention[d]++
		}
	}
	return s
}

// identity keys a person: the student when the device is linked to one, and the
// raw app user id otherwise (an app installed but never activated).
func identity(e rawEvent) string {
	if e.StudentID != nil && *e.StudentID != "" {
		return *e.StudentID
	}
	return e.AppUserID
}
