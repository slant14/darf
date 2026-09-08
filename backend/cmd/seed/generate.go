package main

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/darf/portal/internal/analytics"
	"github.com/darf/portal/internal/domain"
)

// genVideo is the subset of a persisted video the generator needs.
type genVideo struct {
	ID          string
	ClubKey     string // "" for the general DARF library
	Duration    int
	Level       domain.SkillLevel
	Popularity  float64
	PublishedAt time.Time
}

// genStudent is one activated student the generator produces training for.
type genStudent struct {
	ID        string
	AppUserID string
	ClubKey   string
	// Commitment scales how often this student trains: clubs always have a core
	// that trains most days and a tail that shows up occasionally.
	Commitment float64
	// Level bias keeps younger squads on easier drills.
	MaxLevel int
	JoinedAt time.Time
}

// studentBatch collects one student's events; it maps 1:1 onto the envelope the
// mobile contract posts to /app/events.
type studentBatch struct {
	student genStudent
	events  []analytics.BatchEvent
}

// levelReach models how far down the difficulty ladder a student will go.
var levelOrder = map[domain.SkillLevel]int{
	domain.LevelNovice: 1, domain.LevelBeginner: 2, domain.LevelIntermediate: 3,
	domain.LevelAdvanced: 4, domain.LevelExpert: 5,
}

// generate builds `days` of realistic training for every student and returns the
// events grouped per student, ready to be ingested as mobile-contract batches.
func generate(rng *rand.Rand, videos []genVideo, roster []genStudent, days int, now time.Time) []*studentBatch {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	windowStart := today.AddDate(0, 0, -(days - 1))

	eventSeq := 0
	nextClientID := func() *string {
		eventSeq++
		s := fmt.Sprintf("seed-%08d", eventSeq)
		return &s
	}

	// Per-video constants: how well it holds attention and how it is rated.
	type videoProfile struct {
		endRetention float64
		ratingMean   float64
		alpha        float64
	}
	profiles := make(map[string]videoProfile, len(videos))
	for _, v := range videos {
		profiles[v.ID] = videoProfile{
			endRetention: 0.42 + rng.Float64()*0.22, // 42–64% finish the drill
			ratingMean:   3.9 + rng.Float64()*1.0,   // 3.9–4.9 stars
			alpha:        0.65 + rng.Float64()*0.25,
		}
	}

	out := make([]*studentBatch, 0, len(roster))
	for _, student := range roster {
		batch := &studentBatch{student: student}

		// The trainings this student can see: the DARF library plus their club's.
		available := make([]genVideo, 0, len(videos))
		for _, v := range videos {
			if v.ClubKey != "" && v.ClubKey != student.ClubKey {
				continue
			}
			if levelOrder[v.Level] > student.MaxLevel {
				continue
			}
			available = append(available, v)
		}
		if len(available) == 0 {
			continue
		}

		start := windowStart
		if student.JoinedAt.After(start) {
			start = time.Date(student.JoinedAt.Year(), student.JoinedAt.Month(), student.JoinedAt.Day(),
				0, 0, 0, 0, time.UTC)
		}

		for day := start; !day.After(today); day = day.AddDate(0, 0, 1) {
			// Clubs train on a weekly rhythm: more on weekdays around practice,
			// a bounce at the weekend, and a slow ramp as the app takes hold.
			progress := float64(day.Sub(windowStart)) / float64(today.Sub(windowStart)+1)
			trend := 0.55 + 0.85*progress
			weekday := 1.0
			switch day.Weekday() {
			case time.Saturday, time.Sunday:
				weekday = 1.25
			case time.Monday:
				weekday = 0.8
			}
			chance := 0.42 * student.Commitment * trend * weekday
			if rng.Float64() > chance {
				continue
			}

			sessions := 1
			if rng.Float64() < 0.28*student.Commitment {
				sessions = 2
			}
			for i := 0; i < sessions; i++ {
				video := pickVideo(rng, available)
				p := profiles[video.ID]
				at := randomTimeIn(rng, day)
				sessionID := fmt.Sprintf("sess-%s-%d-%d", day.Format("20060102"), rng.Int63(), i)

				// Inverse-sample the watched fraction so the share of sessions
				// still going at x decays smoothly to endRetention — which is
				// exactly the retention curve the video deep-dive renders.
				u := rng.Float64()
				fraction := math.Pow((1-u)/(1-p.endRetention), 1/p.alpha)
				if fraction > 1 {
					fraction = 1
				}
				watched := int(math.Round(fraction * float64(video.Duration)))

				batch.events = append(batch.events, analytics.BatchEvent{
					VideoID:         video.ID,
					Type:            domain.EventViewStart,
					SessionID:       &sessionID,
					PositionSeconds: intPtr(0),
					OccurredAt:      at,
					ClientEventID:   nextClientID(),
				})

				if watched > 0 {
					mid := watched / 3
					if mid > 15 {
						batch.events = append(batch.events, analytics.BatchEvent{
							VideoID:         video.ID,
							Type:            domain.EventProgress,
							SessionID:       &sessionID,
							PositionSeconds: intPtr(mid),
							WatchSeconds:    intPtr(mid),
							OccurredAt:      at.Add(time.Duration(mid) * time.Second),
							ClientEventID:   nextClientID(),
						})
					} else {
						mid = 0
					}
					batch.events = append(batch.events, analytics.BatchEvent{
						VideoID:         video.ID,
						Type:            domain.EventProgress,
						SessionID:       &sessionID,
						PositionSeconds: intPtr(watched),
						WatchSeconds:    intPtr(watched - mid),
						OccurredAt:      at.Add(time.Duration(watched) * time.Second),
						ClientEventID:   nextClientID(),
					})
				}

				if fraction >= 1 {
					// WatchSeconds is nil: the progress pings already accounted
					// for every second trained.
					batch.events = append(batch.events, analytics.BatchEvent{
						VideoID:         video.ID,
						Type:            domain.EventViewComplete,
						SessionID:       &sessionID,
						PositionSeconds: intPtr(video.Duration),
						OccurredAt:      at.Add(time.Duration(video.Duration) * time.Second),
						ClientEventID:   nextClientID(),
					})
				}

				// Students rate a drill occasionally, and mostly when they
				// finished it.
				if rng.Float64() < 0.09*fraction {
					batch.events = append(batch.events, analytics.BatchEvent{
						VideoID:       video.ID,
						Type:          domain.EventRating,
						SessionID:     &sessionID,
						Value:         intPtr(sampleRating(rng, p.ratingMean)),
						OccurredAt:    at.Add(time.Duration(watched) * time.Second),
						ClientEventID: nextClientID(),
					})
				}
			}
		}

		if len(batch.events) > 0 {
			out = append(out, batch)
		}
	}
	return out
}

// pickVideo biases selection towards the popular drills so the top-trainings
// list is stable and believable rather than uniform noise.
func pickVideo(rng *rand.Rand, videos []genVideo) genVideo {
	total := 0.0
	for _, v := range videos {
		total += v.Popularity
	}
	r := rng.Float64() * total
	for _, v := range videos {
		if r < v.Popularity {
			return v
		}
		r -= v.Popularity
	}
	return videos[len(videos)-1]
}

// sampleRating draws a 1–5 star rating clustered around the drill's mean.
func sampleRating(rng *rand.Rand, mean float64) int {
	v := int(math.Round(mean + rng.NormFloat64()*0.6))
	if v < 1 {
		v = 1
	}
	if v > 5 {
		v = 5
	}
	return v
}

// randomTimeIn spreads training across waking hours rather than uniformly, so
// the raw table looks like real usage if anyone inspects it.
func randomTimeIn(rng *rand.Rand, day time.Time) time.Time {
	hour := 7 + rng.Intn(15) // 07:00–21:59 UTC
	return day.Add(time.Duration(hour)*time.Hour +
		time.Duration(rng.Intn(60))*time.Minute +
		time.Duration(rng.Intn(60))*time.Second)
}

func intPtr(v int) *int { return &v }
