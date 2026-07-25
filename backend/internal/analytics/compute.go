// Package analytics owns event ingestion, the daily rollups, and all analytics
// read queries. Reads hit the rollup tables (daily_video_stats,
// daily_audience_stats), never the raw analytics_events.
package analytics

import (
	"time"

	"github.com/darf/portal/internal/domain"
)

// Batch is a decoded ingestion batch (envelope + events). app_user_id and the
// platform/language/country dimensions come from the envelope; per-event fields
// carry the rest.
type Batch struct {
	AppUserID string
	Platform  *domain.Platform
	Language  *domain.Language
	Country   *string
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
	Type            domain.EventType
	PositionSeconds *int
	WatchSeconds    *int
	Value           *int
	SessionID       *string
}

// DailyStats is the computed rollup for one (video, date).
type DailyStats struct {
	Impressions       int
	Views             int
	UniqueViewers     int
	Completes         int
	TotalWatchSeconds int64
	Likes             int
	Shares            int
	FollowsGained     int
	RatingsCount      int
	RatingsSum        int
	RatingsHist       [5]int  // counts of ratings 1..5
	Retention         [10]int // viewers still present at each 10% decile
}

// ComputeDailyStats derives a day's rollup from its raw events. It is pure and
// deterministic so the rollup math can be unit-tested directly.
//
// Retention: for each viewing session (grouped by session_id, else app_user_id)
// that contains a view_start, the furthest position reached maps to a decile;
// the viewer is counted as "present" at that decile and every earlier one. Thus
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
		key := "u:" + e.AppUserID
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
		case domain.EventImpression:
			s.Impressions++
		case domain.EventViewStart:
			s.Views++
			unique[e.AppUserID] = struct{}{}
			getSession(e).started = true
		case domain.EventProgress:
			if e.WatchSeconds != nil {
				s.TotalWatchSeconds += int64(*e.WatchSeconds)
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
				s.TotalWatchSeconds += int64(*e.WatchSeconds)
			}
			ss := getSession(e)
			ss.completed = true
			if e.PositionSeconds != nil && *e.PositionSeconds > ss.maxPos {
				ss.maxPos = *e.PositionSeconds
			}
		case domain.EventLike:
			s.Likes++
		case domain.EventUnlike:
			s.Likes--
		case domain.EventShare:
			s.Shares++
		case domain.EventFollow:
			s.FollowsGained++
		case domain.EventRating:
			if e.Value != nil && *e.Value >= 1 && *e.Value <= 5 {
				s.RatingsCount++
				s.RatingsSum += *e.Value
				s.RatingsHist[*e.Value-1]++
			}
		}
	}
	s.UniqueViewers = len(unique)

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
