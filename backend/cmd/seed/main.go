// Command seed populates a development database with the demo dataset from
// §9 of the brief: an admin, four verified coaches, one pending sign-up, a
// 21-lesson catalogue, and ~90 days of realistic watch analytics.
//
// Events are inserted through the same repository call that backs
// POST /api/v1/app/events, and the rollups are then rebuilt with the same
// RecomputeDay logic the ingest path uses — so the seeded numbers are produced
// by production code, not written into the rollup tables directly.
package main

import (
	"context"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"

	"github.com/darf/portal/internal/analytics"
	"github.com/darf/portal/internal/auth"
	"github.com/darf/portal/internal/config"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/instructors"
	"github.com/darf/portal/internal/store"
)

const (
	defaultPassword = "darf-dev-2026"
	analyticsDays   = 90
	publishSpread   = 120 // published_at is spread across this many days
	viewerCount     = 5000
	eventsPerBatch  = 2000
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed failed: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	days := flag.Int("days", analyticsDays, "days of analytics history to generate")
	seedNum := flag.Int64("seed", 20260720, "PRNG seed; fixed by default so runs are reproducible")
	flag.Parse()

	password := os.Getenv("SEED_PASSWORD")
	if password == "" {
		password = defaultPassword
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	// The API applies migrations on boot, but the seeder may run first.
	if err := store.Migrate(ctx, st); err != nil {
		return err
	}

	started := time.Now()
	fmt.Println("→ resetting seeded tables")
	// analytics_events and videos cascade from instructors, but naming them all
	// keeps the intent explicit and the statement order irrelevant.
	if _, err := st.Pool.Exec(ctx,
		`TRUNCATE analytics_events, daily_video_stats, daily_audience_stats, videos, instructors CASCADE`,
	); err != nil {
		return fmt.Errorf("truncate: %w", err)
	}

	// One bcrypt hash reused across the demo accounts: they all share the same
	// development password, and hashing once keeps the seeder fast.
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}

	instructorRepo := instructors.NewRepo(st.Pool)
	idByKey := make(map[string]string, len(seedInstructors))

	fmt.Println("→ creating accounts")
	for _, s := range seedInstructors {
		in, err := instructorRepo.CreateInstructor(ctx, domain.NewInstructor{
			Email:        s.Email,
			PasswordHash: hash,
			NameRU:       s.NameRU,
			NameEN:       strPtr(s.NameEN),
			Sport:        s.Sport,
			AccentColor:  s.AccentColor,
			Role:         s.Role,
			Status:       s.Status,
			Verified:     s.Verified,
			BioRU:        strPtr(s.BioRU),
			BioEN:        strPtr(s.BioEN),
		})
		if err != nil {
			return fmt.Errorf("create instructor %s: %w", s.Email, err)
		}
		idByKey[s.Key] = in.ID
	}

	rng := rand.New(rand.NewSource(*seedNum))
	now := time.Now().UTC()

	fmt.Println("→ creating catalogue")
	genVideos := make([]genVideo, 0, len(seedVideos))
	for i, v := range seedVideos {
		instructorID, ok := idByKey[v.Instructor]
		if !ok {
			return fmt.Errorf("video %q references unknown instructor %q", v.TitleRU, v.Instructor)
		}
		// Spread publication back over ~120 days, oldest first, so "published_at"
		// ordering and the analytics window overlap in an interesting way.
		offset := publishSpread - (i * publishSpread / len(seedVideos))
		publishedAt := now.AddDate(0, 0, -offset).Add(time.Duration(rng.Intn(12)) * time.Hour)

		var id string
		err := st.Pool.QueryRow(ctx, `
			INSERT INTO videos
				(instructor_id, title_ru, title_en, description_ru, description_en,
				 sport, skill_level, tags, duration_seconds, points, is_free,
				 storage_key, playback_url, thumbnail_url, status, published_at, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,'published',$15,$15)
			RETURNING id`,
			instructorID, v.TitleRU, strPtr(v.TitleEN), strPtr(v.DescRU), strPtr(v.DescEN),
			string(v.Sport), string(v.Level), v.Tags, v.Duration, v.Points, v.IsFree,
			fmt.Sprintf("videos/seed-%02d/master.mp4", i+1),
			fmt.Sprintf("%s/videos/seed-%02d/master.mp4", strings.TrimRight(cfg.S3PublicURL, "/"), i+1),
			fmt.Sprintf("%s/videos/seed-%02d/thumbnail.jpg", strings.TrimRight(cfg.S3PublicURL, "/"), i+1),
			publishedAt,
		).Scan(&id)
		if err != nil {
			return fmt.Errorf("insert video %q: %w", v.TitleRU, err)
		}

		genVideos = append(genVideos, genVideo{
			ID: id, Duration: v.Duration, Points: v.Points, IsFree: v.IsFree,
			Level: v.Level, Popularity: v.Popularity, PublishedAt: publishedAt,
		})
	}

	fmt.Printf("→ generating %d days of analytics\n", *days)
	viewers := makeViewers(rng, viewerCount)
	batches := generate(rng, genVideos, viewers, *days, now)

	repo := analytics.NewRepo(st.Pool)
	total := 0
	for _, ub := range batches {
		// Each chunk is exactly the payload shape POST /app/events accepts.
		for start := 0; start < len(ub.events); start += eventsPerBatch {
			end := start + eventsPerBatch
			if end > len(ub.events) {
				end = len(ub.events)
			}
			platform, language := ub.viewer.Platform, ub.viewer.Language
			country := ub.viewer.Country
			accepted, _, err := repo.InsertEvents(ctx, analytics.Batch{
				AppUserID: ub.viewer.ID,
				Platform:  &platform,
				Language:  &language,
				Country:   &country,
				Events:    ub.events[start:end],
			})
			if err != nil {
				return fmt.Errorf("ingest events: %w", err)
			}
			total += accepted
		}
	}
	fmt.Printf("  %s events ingested across %d viewers\n", thousands(total), len(batches))

	fmt.Println("→ rebuilding daily rollups")
	if err := repo.RecomputeAll(ctx); err != nil {
		return fmt.Errorf("recompute rollups: %w", err)
	}

	printSummary(ctx, st, password, time.Since(started))
	return nil
}

func printSummary(ctx context.Context, st *store.Store, password string, elapsed time.Duration) {
	var videos, cells int
	_ = st.Pool.QueryRow(ctx, `SELECT count(*) FROM videos`).Scan(&videos)
	_ = st.Pool.QueryRow(ctx, `SELECT count(*) FROM daily_video_stats`).Scan(&cells)

	fmt.Printf("\n✓ seeded in %s — %d published lessons, %s daily rollup rows\n\n",
		elapsed.Round(time.Millisecond), videos, thousands(cells))

	fmt.Println("  Development sign-in — every account shares this password:")
	fmt.Printf("    password: %s\n\n", password)
	fmt.Printf("    %-22s %s\n", "admin@darf.app", "admin")
	for _, s := range seedInstructors {
		if s.Role == domain.RoleAdmin {
			continue
		}
		note := "instructor"
		if s.Status == domain.StatusPending {
			note = "instructor (pending approval)"
		}
		fmt.Printf("    %-22s %s\n", s.Email, note)
	}
	fmt.Println()
}

// thousands renders 123456 as "123,456" for readable console output.
func thousands(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
	}
	for i := lead; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func strPtr(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}
