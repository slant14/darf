// Command seed populates a development database with a believable club dataset:
// DARF staff, three clubs on different plans, their trainers and students, the
// activation codes those students scanned, a training library, special-training
// requests in mid-flight, and ~90 days of training analytics.
//
// Events are inserted through the same repository call that backs
// POST /api/v1/app/events, and the rollups are then rebuilt with the same
// recompute logic the ingest path uses — so the seeded numbers are produced by
// production code, not written into the rollup tables directly.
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
	"github.com/darf/portal/internal/billing"
	"github.com/darf/portal/internal/clubs"
	"github.com/darf/portal/internal/codes"
	"github.com/darf/portal/internal/config"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/store"
	"github.com/darf/portal/internal/students"
	"github.com/darf/portal/internal/training"
)

const (
	defaultPassword = "darf-dev-2026"
	analyticsDays   = 90
	publishSpread   = 120 // published_at is spread across this many days
	eventsPerBatch  = 2000
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed failed: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	days := flag.Int("days", analyticsDays, "days of training history to generate")
	seedNum := flag.Int64("seed", 20260904, "PRNG seed; fixed by default so runs are reproducible")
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
	// Everything cascades from clubs and videos, but naming the tables keeps the
	// intent explicit and the statement order irrelevant.
	if _, err := st.Pool.Exec(ctx, `
		TRUNCATE analytics_events, daily_video_stats, student_video_stats, messages,
		         training_requests, activation_codes, qr_credits, qr_orders, students,
		         videos, trainers, users, clubs CASCADE`); err != nil {
		return fmt.Errorf("truncate: %w", err)
	}

	// One bcrypt hash reused across the demo accounts: they all share the same
	// development password, and hashing once keeps the seeder fast.
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}

	clubRepo := clubs.NewRepo(st.Pool)
	studentRepo := students.NewRepo(st.Pool)
	codeService := codes.NewService(st.Pool, cfg.ActivationBaseURL)
	requestRepo := training.NewRepo(st.Pool)
	analyticsRepo := analytics.NewRepo(st.Pool)

	rng := rand.New(rand.NewSource(*seedNum))
	now := time.Now().UTC()

	fmt.Println("→ creating DARF staff")
	admin, err := clubRepo.CreateUser(ctx, domain.NewUser{
		Email: "admin@darf.app", PasswordHash: hash, Name: "DARF Admin",
		Role: domain.RoleAdmin, Status: domain.StatusActive,
	})
	if err != nil {
		return fmt.Errorf("create admin: %w", err)
	}

	fmt.Println("→ creating clubs, trainers and rosters")
	clubIDs := map[string]*domain.Club{}
	roster := []genStudent{}
	nameCursor := 0

	for _, sc := range seedClubs {
		_, club, err := clubRepo.RegisterClub(ctx,
			domain.NewClub{
				Name: sc.Name, City: strPtr(sc.City), Plan: sc.Plan,
				PrimaryColor: sc.PrimaryColor, SecondaryColor: sc.SecondaryColor,
				Status: domain.StatusPending,
			},
			domain.NewUser{
				Email: sc.OwnerEmail, PasswordHash: hash, Name: sc.OwnerName,
				Role: domain.RoleOwner, Status: domain.StatusPending,
			})
		if err != nil {
			return fmt.Errorf("register club %s: %w", sc.Name, err)
		}
		// Approving through the repo is what a DARF admin does in the portal; it
		// also activates the accounts waiting with the club.
		if sc.Status == domain.StatusActive {
			if club, err = clubRepo.SetClubStatus(ctx, club.ID, domain.StatusActive); err != nil {
				return fmt.Errorf("approve club %s: %w", sc.Name, err)
			}
		}
		// Back-date the subscription so the billing period looks lived-in.
		if _, err := st.Pool.Exec(ctx,
			`UPDATE clubs SET plan_started_at = $2, created_at = $2 WHERE id = $1`,
			club.ID, now.AddDate(0, 0, -140)); err != nil {
			return err
		}
		club.PlanStartedAt = now.AddDate(0, 0, -140)
		clubIDs[sc.Key] = club

		if sc.StaffEmail != "" {
			if _, err := clubRepo.CreateUser(ctx, domain.NewUser{
				ClubID: &club.ID, Email: sc.StaffEmail, PasswordHash: hash, Name: sc.StaffName,
				Role: domain.RoleStaff, Status: domain.StatusActive,
			}); err != nil {
				return fmt.Errorf("create staff %s: %w", sc.StaffEmail, err)
			}
		}

		// A paid top-up before the codes are issued, so the ledger shows both a
		// plan grant and a purchase (and the roster can exceed the quota).
		if sc.PurchasedCodes > 0 {
			order, err := codeService.CreateOrder(ctx, club, "", sc.PurchasedCodes)
			if err != nil {
				return fmt.Errorf("order codes for %s: %w", sc.Name, err)
			}
			if _, err := codeService.MarkPaid(ctx, club.ID, order.ID); err != nil {
				return fmt.Errorf("pay order for %s: %w", sc.Name, err)
			}
		}
		if sc.PendingOrder > 0 {
			if _, err := codeService.CreateOrder(ctx, club, "", sc.PendingOrder); err != nil {
				return fmt.Errorf("pending order for %s: %w", sc.Name, err)
			}
		}

		for i := 0; i < sc.StudentCount; i++ {
			name := studentNames[nameCursor%len(studentNames)]
			nameCursor++
			squad := squads[i%len(squads)]
			student, err := studentRepo.Create(ctx, club.ID, name, &squad)
			if err != nil {
				return fmt.Errorf("create student %s: %w", name, err)
			}
			joined := now.AddDate(0, 0, -(*days)+rng.Intn(*days/3))
			if _, err := st.Pool.Exec(ctx, `UPDATE students SET created_at = $2 WHERE id = $1`,
				student.ID, joined); err != nil {
				return err
			}

			code, err := codeService.Issue(ctx, club, student.ID, domain.ReasonInitial)
			if err != nil {
				return fmt.Errorf("issue code for %s: %w", name, err)
			}
			// The last few students of each club never scanned their QR: they
			// are the "invited" rows the club chases up.
			if i >= sc.StudentCount-sc.NeverScanned {
				continue
			}
			act, err := codeService.Activate(ctx, code.Code, fmt.Sprintf("device-%s-%03d", sc.Key, i))
			if err != nil {
				return fmt.Errorf("activate code for %s: %w", name, err)
			}
			if _, err := st.Pool.Exec(ctx, `UPDATE students SET activated_at = $2 WHERE id = $1`,
				student.ID, joined); err != nil {
				return err
			}

			// A couple of students changed phone: their first code is retired and
			// a replacement is issued, which is the flow the portal offers.
			if i == 3 || i == 11 {
				replacement, err := codeService.Issue(ctx, club, student.ID, domain.ReasonDeviceChange)
				if err != nil {
					return fmt.Errorf("reissue code for %s: %w", name, err)
				}
				if _, err := codeService.Activate(ctx, replacement.Code,
					fmt.Sprintf("device-%s-%03d-new", sc.Key, i)); err != nil {
					return fmt.Errorf("activate replacement for %s: %w", name, err)
				}
			}

			roster = append(roster, genStudent{
				ID:         student.ID,
				AppUserID:  act.AppUserID,
				ClubKey:    sc.Key,
				Commitment: 0.35 + rng.Float64()*0.9,
				MaxLevel:   maxLevelFor(squad),
				JoinedAt:   joined,
			})
		}

		for _, t := range seedTrainers {
			if t.Club != sc.Key {
				continue
			}
			trainer, err := clubRepo.CreateTrainer(ctx, club.ID, t.Name, strPtr(t.Title), nil)
			if err != nil {
				return fmt.Errorf("create trainer %s: %w", t.Name, err)
			}
			trainerIDs[t.Key] = trainer.ID
		}
	}

	fmt.Println("→ publishing the training library")
	genVideos := make([]genVideo, 0, len(seedVideos))
	for i, v := range seedVideos {
		var clubID *string
		if v.Club != "" {
			clubID = &clubIDs[v.Club].ID
		}
		var trainerID *string
		if v.Trainer != "" {
			id := trainerIDs[v.Trainer]
			trainerID = &id
		}
		// Spread publication back over ~120 days so the analytics window and the
		// catalogue overlap in an interesting way.
		offset := publishSpread - (i * publishSpread / len(seedVideos))
		publishedAt := now.AddDate(0, 0, -offset).Add(time.Duration(rng.Intn(12)) * time.Hour)

		var id string
		err := st.Pool.QueryRow(ctx, `
			INSERT INTO videos
				(club_id, trainer_id, title_ru, title_en, description_ru, description_en,
				 skill_level, tags, duration_seconds, points, storage_key, playback_url,
				 thumbnail_url, status, published_at, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'published',$14,$14)
			RETURNING id`,
			clubID, trainerID, v.TitleRU, strPtr(v.TitleEN), strPtr(v.DescRU), strPtr(v.DescEN),
			string(v.Level), v.Tags, v.Duration, v.Points,
			fmt.Sprintf("videos/seed-%02d/master.mp4", i+1),
			fmt.Sprintf("%s/videos/seed-%02d/master.mp4", strings.TrimRight(cfg.S3PublicURL, "/"), i+1),
			fmt.Sprintf("%s/videos/seed-%02d/thumbnail.jpg", strings.TrimRight(cfg.S3PublicURL, "/"), i+1),
			publishedAt,
		).Scan(&id)
		if err != nil {
			return fmt.Errorf("insert video %q: %w", v.TitleRU, err)
		}
		genVideos = append(genVideos, genVideo{
			ID: id, ClubKey: v.Club, Duration: v.Duration, Level: v.Level,
			Popularity: v.Popularity, PublishedAt: publishedAt,
		})
	}

	fmt.Println("→ creating special-training requests and mailbox threads")
	if err := seedRequestsAndMail(ctx, st, requestRepo, clubIDs, admin.ID, cfg.S3PublicURL, now); err != nil {
		return err
	}

	fmt.Printf("→ generating %d days of training for %d students\n", *days, len(roster))
	batches := generate(rng, genVideos, roster, *days, now)

	total := 0
	for _, b := range batches {
		studentID := b.student.ID
		clubID := clubIDs[b.student.ClubKey].ID
		for start := 0; start < len(b.events); start += eventsPerBatch {
			end := start + eventsPerBatch
			if end > len(b.events) {
				end = len(b.events)
			}
			accepted, _, _, err := analyticsRepo.InsertEvents(ctx, analytics.Batch{
				AppUserID: b.student.AppUserID,
				StudentID: &studentID,
				ClubID:    &clubID,
				Events:    b.events[start:end],
			})
			if err != nil {
				return fmt.Errorf("ingest events: %w", err)
			}
			total += accepted
		}
	}
	fmt.Printf("  %s events ingested\n", thousands(total))

	fmt.Println("→ rebuilding rollups")
	if err := analyticsRepo.RecomputeAll(ctx); err != nil {
		return fmt.Errorf("recompute rollups: %w", err)
	}

	printSummary(ctx, st, codeService, clubIDs, password, time.Since(started))
	return nil
}

// trainerIDs maps the catalogue's trainer handles to their created rows.
var trainerIDs = map[string]string{}

// maxLevelFor keeps the younger squads on the easier half of the library.
func maxLevelFor(squad string) int {
	switch squad {
	case "U13":
		return 2
	case "U15":
		return 3
	case "U17":
		return 4
	default:
		return 5
	}
}

// seedRequestsAndMail creates the special-training requests in their target
// state, driving each transition through the repository the API uses.
func seedRequestsAndMail(ctx context.Context, st *store.Store, repo *training.Repo,
	clubIDs map[string]*domain.Club, adminID, publicURL string, now time.Time) error {

	for i, sr := range seedRequests {
		club := clubIDs[sr.Club]
		req, err := repo.Create(ctx, training.NewRequest{
			ClubID: club.ID, Title: sr.Title, Description: sr.Description,
			SkillLevel: sr.Level, Tags: sr.Tags,
			Equipment: strPtr(sr.Equipment), Athletes: intPtrOrNil(sr.Athletes),
		})
		if err != nil {
			return fmt.Errorf("create request %q: %w", sr.Title, err)
		}
		// A draft has no reference video yet; everything past it does. There is
		// no production path for "pretend ffmpeg ran", so the seeder writes the
		// processed media fields directly.
		if sr.Status != domain.RequestDraft {
			if _, err := st.Pool.Exec(ctx, `
				UPDATE training_requests
				SET storage_key = $2, playback_url = $3, thumbnail_url = $4,
				    duration_seconds = $5, media_status = 'ready', created_at = $6
				WHERE id = $1`,
				req.ID,
				fmt.Sprintf("requests/seed-%02d/master.mp4", i+1),
				fmt.Sprintf("%s/requests/seed-%02d/master.mp4", strings.TrimRight(publicURL, "/"), i+1),
				fmt.Sprintf("%s/requests/seed-%02d/thumbnail.jpg", strings.TrimRight(publicURL, "/"), i+1),
				180+i*40, now.AddDate(0, 0, -12+i*3)); err != nil {
				return err
			}
			if _, err := repo.SetStatus(ctx, req.ID, domain.RequestSubmitted, domain.RequestDraft); err != nil {
				return err
			}
			id := req.ID
			if _, err := repo.CreateMessage(ctx, training.NewMessage{
				ClubID: club.ID, RequestID: &id, Sender: domain.SenderPlatform,
				Subject: "Request received: " + req.Title,
				Body: "Thank you — our experts are reviewing your exercise. " +
					"You will get the implementation price in this mailbox.",
			}); err != nil {
				return err
			}
		}
		if sr.Status == domain.RequestQuoted {
			if _, err := repo.SetStatus(ctx, req.ID, domain.RequestInReview, domain.RequestSubmitted); err != nil {
				return err
			}
			if _, err := repo.SaveQuote(ctx, req.ID, training.Quote{
				Complexity: sr.Complexity, PriceCents: sr.PriceCents,
				Notes: sr.ExpertNotes, ReviewedBy: adminID,
			}); err != nil {
				return err
			}
			id := req.ID
			if _, err := repo.CreateMessage(ctx, training.NewMessage{
				ClubID: club.ID, RequestID: &id, Sender: domain.SenderPlatform, AuthorID: adminID,
				Subject: "Quote for " + req.Title,
				Body: fmt.Sprintf("Our experts reviewed “%s”.\n\nTechnical complexity: %s\n"+
					"Implementation price: $%s\n\n%s\n\nAccept the quote in the request page "+
					"and we will start building the exercise.",
					req.Title, sr.Complexity, billing.FormatCents(sr.PriceCents), sr.ExpertNotes),
			}); err != nil {
				return err
			}
		}
	}

	// A general announcement so the mailbox is not only about requests.
	for key, club := range clubIDs {
		if key == "vostok" {
			continue
		}
		if _, err := repo.CreateMessage(ctx, training.NewMessage{
			ClubID: club.ID, Sender: domain.SenderPlatform, AuthorID: adminID,
			Subject: "New trainings in the DARF library",
			Body: "Four new general trainings are live for your students this week, " +
				"including finishing on the run and one-on-one defending.",
		}); err != nil {
			return err
		}
	}
	return nil
}

func printSummary(ctx context.Context, st *store.Store, codeService *codes.Service,
	clubIDs map[string]*domain.Club, password string, elapsed time.Duration) {

	var studentCount, codeCount, videoCount, cells int
	_ = st.Pool.QueryRow(ctx, `SELECT count(*) FROM students`).Scan(&studentCount)
	_ = st.Pool.QueryRow(ctx, `SELECT count(*) FROM activation_codes`).Scan(&codeCount)
	_ = st.Pool.QueryRow(ctx, `SELECT count(*) FROM videos`).Scan(&videoCount)
	_ = st.Pool.QueryRow(ctx, `SELECT count(*) FROM student_video_stats`).Scan(&cells)

	fmt.Printf("\n✓ seeded in %s — %d clubs, %d students, %d activation codes, %d trainings, %s rollup rows\n\n",
		elapsed.Round(time.Millisecond), len(clubIDs), studentCount, codeCount, videoCount, thousands(cells))

	fmt.Println("  Development sign-in — every account shares this password:")
	fmt.Printf("    password: %s\n\n", password)
	fmt.Printf("    %-28s %s\n", "admin@darf.app", "DARF staff")
	for _, sc := range seedClubs {
		note := fmt.Sprintf("owner · %s", sc.Name)
		if sc.Status != domain.StatusActive {
			note += " (awaiting approval)"
		}
		fmt.Printf("    %-28s %s\n", sc.OwnerEmail, note)
		if sc.StaffEmail != "" {
			fmt.Printf("    %-28s %s\n", sc.StaffEmail, "staff · "+sc.Name)
		}
	}

	fmt.Println()
	for _, sc := range seedClubs {
		club, ok := clubIDs[sc.Key]
		if !ok {
			continue
		}
		credits, err := codeService.Balance(ctx, club)
		if err != nil {
			continue
		}
		fmt.Printf("    %-22s %s plan · %d codes issued · %d left\n",
			sc.Name, credits.Plan, credits.IssuedTotal, credits.Balance)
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

func intPtrOrNil(v int) *int {
	if v == 0 {
		return nil
	}
	return &v
}
