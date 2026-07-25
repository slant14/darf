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
	Duration    int
	Points      int
	IsFree      bool
	Level       domain.SkillLevel
	Popularity  float64
	PublishedAt time.Time
}

// viewer is one synthetic app user. Platform/language/country are properties of
// the device, so they stay fixed for the user's whole history.
type viewer struct {
	ID       string
	Platform domain.Platform
	Language domain.Language
	Country  string
}

// userBatch collects one viewer's events; it maps 1:1 onto the envelope the
// mobile contract posts to /app/events.
type userBatch struct {
	viewer viewer
	events []analytics.BatchEvent
}

// Weighted country mix from the brief: RU-dominant with a CIS core and a tail.
var countryMix = []struct {
	code   string
	weight float64
}{
	{"RU", 55}, {"KZ", 12}, {"BY", 8}, {"UA", 7}, {"UZ", 5},
	{"AM", 4}, {"GE", 3}, {"DE", 3}, {"IL", 2}, {"US", 1},
}

func pickCountry(rng *rand.Rand) string {
	total := 0.0
	for _, c := range countryMix {
		total += c.weight
	}
	r := rng.Float64() * total
	for _, c := range countryMix {
		if r < c.weight {
			return c.code
		}
		r -= c.weight
	}
	return "RU"
}

// pickViewer biases selection towards a small core of heavy users: roughly a
// third of plays come from the most active ~12% of the audience. Without this
// every play lands on a different account and unique_viewers tracks views
// almost exactly, which is not how a real catalogue behaves.
func pickViewer(rng *rand.Rand, viewers []viewer) viewer {
	core := len(viewers) * 12 / 100
	if core > 0 && rng.Float64() < 0.35 {
		return viewers[rng.Intn(core)]
	}
	return viewers[rng.Intn(len(viewers))]
}

func makeViewers(rng *rand.Rand, n int) []viewer {
	vs := make([]viewer, n)
	for i := range vs {
		platform := domain.PlatformAndroid
		if rng.Float64() < 0.60 { // ~60% iOS / ~40% Android
			platform = domain.PlatformIOS
		}
		language := domain.LangEN
		if rng.Float64() < 0.80 { // ~80% RU / ~20% EN
			language = domain.LangRU
		}
		vs[i] = viewer{
			ID:       fmt.Sprintf("app-user-%05d", i+1),
			Platform: platform,
			Language: language,
			Country:  pickCountry(rng),
		}
	}
	return vs
}

// levelReach models the catalogue shape the brief asks for: novice lessons pull
// the widest audience and reach narrows as difficulty climbs.
var levelReach = map[domain.SkillLevel]float64{
	domain.LevelNovice:       1.25,
	domain.LevelBeginner:     1.10,
	domain.LevelIntermediate: 0.92,
	domain.LevelAdvanced:     0.74,
	domain.LevelExpert:       0.58,
}

// generate builds ~`days` days of realistic events for every video and returns
// them grouped per viewer, ready to be ingested as mobile-contract batches.
func generate(rng *rand.Rand, videos []genVideo, viewers []viewer, days int, now time.Time) []*userBatch {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	windowStart := today.AddDate(0, 0, -(days - 1))

	byUser := make(map[string]*userBatch, len(viewers))
	for _, v := range viewers {
		byUser[v.ID] = &userBatch{viewer: v}
	}

	eventSeq := 0
	nextClientID := func() *string {
		eventSeq++
		s := fmt.Sprintf("seed-%08d", eventSeq)
		return &s
	}

	for _, video := range videos {
		// Per-video constants: how far viewers get, how they rate it, and how
		// well the card converts impressions into views.
		endRetention := 0.35 + rng.Float64()*0.20 // 35–55% reach the end
		ratingMean := 3.8 + rng.Float64()*1.1     // 3.8–4.9 stars
		ctr := 0.14 + rng.Float64()*0.16          // 14–30% of impressions convert
		alpha := 0.65 + rng.Float64()*0.25        // retention curve steepness

		start := windowStart
		if video.PublishedAt.After(start) {
			start = time.Date(
				video.PublishedAt.Year(), video.PublishedAt.Month(), video.PublishedAt.Day(),
				0, 0, 0, 0, time.UTC,
			)
		}

		for day := start; !day.After(today); day = day.AddDate(0, 0, 1) {
			// Audience grows steadily across the window, with a weekend lift.
			progressThroughWindow := float64(day.Sub(windowStart)) / float64(today.Sub(windowStart)+1)
			trend := 0.62 + 0.78*progressThroughWindow
			weekend := 1.0
			if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
				weekend = 1.28
			}
			free := 1.0
			if video.IsFree {
				free = 1.25
			}

			expected := 11.0 * video.Popularity * levelReach[video.Level] * trend * weekend * free
			views := int(math.Round(expected * (0.75 + rng.Float64()*0.5)))
			if views < 0 {
				views = 0
			}
			impressions := int(math.Round(float64(views) / ctr))

			// Impressions: the card was shown in a feed, nothing was watched.
			for i := 0; i < impressions; i++ {
				v := pickViewer(rng, viewers)
				byUser[v.ID].events = append(byUser[v.ID].events, analytics.BatchEvent{
					VideoID:       video.ID,
					Type:          domain.EventImpression,
					OccurredAt:    randomTimeIn(rng, day),
					ClientEventID: nextClientID(),
				})
			}

			for i := 0; i < views; i++ {
				v := pickViewer(rng, viewers)
				ub := byUser[v.ID]
				sessionID := fmt.Sprintf("sess-%s-%d-%d", day.Format("20060102"), rng.Int63(), i)
				at := randomTimeIn(rng, day)

				// Inverse-sample the watch fraction so that the share of sessions
				// still watching at x decays smoothly from 100% to endRetention —
				// which is exactly the retention curve the deep-dive renders.
				u := rng.Float64()
				fraction := math.Pow((1-u)/(1-endRetention), 1/alpha)
				if fraction > 1 {
					fraction = 1
				}
				watched := int(math.Round(fraction * float64(video.Duration)))

				ub.events = append(ub.events, analytics.BatchEvent{
					VideoID:         video.ID,
					Type:            domain.EventViewStart,
					SessionID:       &sessionID,
					PositionSeconds: intPtr(0),
					OccurredAt:      at,
					ClientEventID:   nextClientID(),
				})

				// Progress pings carry cumulative watch seconds; the furthest
				// position reached is what maps onto a retention decile.
				if watched > 0 {
					mid := watched / 3
					if mid > 15 {
						ub.events = append(ub.events, analytics.BatchEvent{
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
					ub.events = append(ub.events, analytics.BatchEvent{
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
					// WatchSeconds is left nil: the progress pings already
					// accounted for every second watched.
					ub.events = append(ub.events, analytics.BatchEvent{
						VideoID:         video.ID,
						Type:            domain.EventViewComplete,
						SessionID:       &sessionID,
						PositionSeconds: intPtr(video.Duration),
						OccurredAt:      at.Add(time.Duration(video.Duration) * time.Second),
						ClientEventID:   nextClientID(),
					})
				}

				// Engagement scales with how much of the lesson was actually watched.
				engaged := at.Add(time.Duration(watched) * time.Second)
				if rng.Float64() < 0.14*fraction {
					ub.events = append(ub.events, engagement(video.ID, domain.EventLike, &sessionID, engaged, nextClientID()))
				}
				if rng.Float64() < 0.04*fraction {
					ub.events = append(ub.events, engagement(video.ID, domain.EventShare, &sessionID, engaged, nextClientID()))
				}
				if rng.Float64() < 0.025*fraction {
					ub.events = append(ub.events, engagement(video.ID, domain.EventFollow, &sessionID, engaged, nextClientID()))
				}
				if rng.Float64() < 0.07*fraction {
					ub.events = append(ub.events, analytics.BatchEvent{
						VideoID:       video.ID,
						Type:          domain.EventRating,
						SessionID:     &sessionID,
						Value:         intPtr(sampleRating(rng, ratingMean)),
						OccurredAt:    engaged,
						ClientEventID: nextClientID(),
					})
				}
			}
		}
	}

	batches := make([]*userBatch, 0, len(byUser))
	for _, ub := range byUser {
		if len(ub.events) > 0 {
			batches = append(batches, ub)
		}
	}
	return batches
}

func engagement(videoID string, t domain.EventType, session *string, at time.Time, clientID *string) analytics.BatchEvent {
	return analytics.BatchEvent{
		VideoID:       videoID,
		Type:          t,
		SessionID:     session,
		OccurredAt:    at,
		ClientEventID: clientID,
	}
}

// sampleRating draws a 1–5 star rating clustered around the video's mean.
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

// randomTimeIn spreads events across waking hours rather than uniformly, so
// hourly patterns look plausible if anyone inspects the raw table.
func randomTimeIn(rng *rand.Rand, day time.Time) time.Time {
	hour := 7 + rng.Intn(16) // 07:00–22:59 UTC
	return day.Add(time.Duration(hour)*time.Hour +
		time.Duration(rng.Intn(60))*time.Minute +
		time.Duration(rng.Intn(60))*time.Second)
}

func intPtr(v int) *int { return &v }
