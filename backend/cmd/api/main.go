package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/darf/portal/internal/analytics"
	"github.com/darf/portal/internal/app"
	"github.com/darf/portal/internal/auth"
	"github.com/darf/portal/internal/clubs"
	"github.com/darf/portal/internal/codes"
	"github.com/darf/portal/internal/config"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/media"
	"github.com/darf/portal/internal/store"
	"github.com/darf/portal/internal/students"
	"github.com/darf/portal/internal/training"
	"github.com/darf/portal/internal/videos"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	migrateOnly := flag.Bool("migrate-only", false, "apply migrations and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	if err := store.Migrate(ctx, st); err != nil {
		return err
	}
	if *migrateOnly {
		slog.Info("migrate-only: done")
		return nil
	}

	r := buildRouter(ctx, cfg, st)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		slog.Info("api listening", "addr", cfg.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func buildRouter(ctx context.Context, cfg *config.Config, st *store.Store) http.Handler {
	// Repositories
	clubRepo := clubs.NewRepo(st.Pool)
	studentRepo := students.NewRepo(st.Pool)
	videoRepo := videos.NewRepo(st.Pool)
	requestRepo := training.NewRepo(st.Pool)
	analyticsRepo := analytics.NewRepo(st.Pool)

	// Media: storage + probe + one processing worker per media owner. Both
	// workers share the storage client and ffmpeg wrapper; they differ only in
	// which table they write results back to.
	storage := media.NewStorage(cfg)
	// Best-effort: the API stays useful (auth, analytics reads) even if object
	// storage is down, so a failure here is logged rather than fatal.
	if err := storage.EnsureBucket(ctx); err != nil {
		slog.Warn("could not prepare object storage bucket", "error", err)
	}
	prober := media.NewProber(cfg.FFprobePath, cfg.FFmpegPath)
	videoWorker := media.NewWorker(storage, prober, videoRepo, 128)
	videoWorker.Start(ctx, 2)
	requestWorker := media.NewWorker(storage, prober, requestRepo, 64)
	requestWorker.Start(ctx, 1)

	// Auth
	authenticator := auth.NewAuthenticator(cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	authOpts := auth.Options{CookieSecure: cfg.CookieSecure, CookieDomain: cfg.CookieDomain}
	authService := auth.NewService(authenticator, clubRepo, authOpts)
	authHandler := auth.NewHandler(authService, authenticator, authOpts)
	mw := auth.NewMiddleware(authenticator)

	// Services + handlers
	codeService := codes.NewService(st.Pool, cfg.ActivationBaseURL)
	analyticsService := analytics.NewService(analyticsRepo)

	clubHandler := clubs.NewHandler(clubRepo)
	codeHandler := codes.NewHandler(codeService, clubRepo)
	studentHandler := students.NewHandler(studentRepo, codeService, clubRepo)
	analyticsHandler := analytics.NewHandler(analyticsService)
	uploadLimits := videos.UploadLimits{
		MaxBytes: cfg.MaxUploadBytes, MaxDuration: cfg.MaxDurationSecs, AllowedMIME: cfg.AllowedMimeTypes,
	}
	videoHandler := videos.NewHandler(videoRepo, clubRepo, storage, videoWorker, uploadLimits)
	trainingHandler := training.NewHandler(requestRepo, storage, requestWorker,
		training.UploadLimits{MaxBytes: cfg.MaxUploadBytes, AllowedMIME: cfg.AllowedMimeTypes})
	appHandler := app.NewHandler(videoRepo, studentRepo, codeService, clubRepo, analyticsService, cfg.AppAPIKey)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(httpx.RequestLogger)
	r.Use(httpx.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSOrigins,
		AllowedMethods:   []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-DARF-App-Key"},
		ExposedHeaders:   []string{"X-Request-Id"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		status, code := "ok", http.StatusOK
		if err := st.Health(req.Context()); err != nil {
			status, code = "degraded", http.StatusServiceUnavailable
		}
		httpx.JSON(w, req, code, map[string]any{"status": status, "time": time.Now().UTC()})
	})

	r.Route("/api/v1", func(r chi.Router) {
		// Public auth + mobile contract
		authHandler.RegisterRoutes(r, mw)
		appHandler.RegisterRoutes(r)

		// Authenticated: own account (allowed while the club awaits approval)
		r.Group(func(r chi.Router) {
			r.Use(mw.RequireAuth)
			r.Get("/me/profile", clubHandler.GetProfile)
			r.Patch("/me/profile", clubHandler.UpdateProfile)
			r.Post("/me/password", clubHandler.ChangePassword)
		})

		// Authenticated + active club
		r.Group(func(r chi.Router) {
			r.Use(mw.RequireAuth)
			r.Use(mw.RequireActive)
			r.Use(mw.RequireClub)

			// Club settings, staff and trainers
			r.Get("/club", clubHandler.GetClub)
			r.Patch("/club", clubHandler.UpdateClub)
			r.Get("/club/users", clubHandler.ListUsers)
			r.Get("/trainers", clubHandler.ListTrainers)
			r.Post("/trainers", clubHandler.CreateTrainer)
			r.Patch("/trainers/{id}", clubHandler.UpdateTrainer)
			r.Delete("/trainers/{id}", clubHandler.DeleteTrainer)

			// Roster and activation codes
			r.Get("/students", studentHandler.List)
			r.Post("/students", studentHandler.Create)
			r.Get("/students/filters", studentHandler.Filters)
			r.Route("/students/{id}", func(r chi.Router) {
				r.Get("/", studentHandler.Get)
				r.Patch("/", studentHandler.Update)
				r.Delete("/", studentHandler.Delete)
				r.Get("/qr", codeHandler.GetStudentCode)
				r.Post("/qr", codeHandler.IssueForStudent)
			})
			r.Get("/qr-codes", codeHandler.ListCodes)
			r.Post("/qr-codes/{id}/revoke", codeHandler.RevokeCode)

			// Credits, pricing and orders
			r.Get("/qr-credits", codeHandler.Credits)
			r.Get("/qr-pricing", codeHandler.Pricing)
			r.Get("/qr-orders", codeHandler.ListOrdersHandler)
			r.Get("/qr-orders/quote", codeHandler.Quote)
			r.Post("/qr-orders", codeHandler.CreateOrderHandler)
			r.Post("/qr-orders/{id}/pay", codeHandler.PayOrder)
			r.Post("/qr-orders/{id}/cancel", codeHandler.CancelOrderHandler)

			// Club videos
			r.Get("/me/videos", videoHandler.ListMine)
			r.Post("/videos", videoHandler.Create)
			r.Route("/videos/{id}", func(r chi.Router) {
				r.Get("/", videoHandler.Get)
				r.Patch("/", videoHandler.Update)
				r.Delete("/", videoHandler.Delete)
				r.Post("/upload-url", videoHandler.UploadURL)
				r.Post("/complete", videoHandler.Complete)
				r.Post("/thumbnail-url", videoHandler.ThumbnailURL)
				r.Post("/publish", videoHandler.Publish)
				r.Post("/archive", videoHandler.Archive)
			})

			// Special training requests
			r.Get("/training-requests", trainingHandler.List)
			r.Post("/training-requests", trainingHandler.Create)
			r.Route("/training-requests/{id}", func(r chi.Router) {
				r.Get("/", trainingHandler.Get)
				r.Patch("/", trainingHandler.Update)
				r.Delete("/", trainingHandler.Delete)
				r.Post("/upload-url", trainingHandler.UploadURL)
				r.Post("/complete", trainingHandler.Complete)
				r.Post("/submit", trainingHandler.Submit)
				r.Post("/accept", trainingHandler.Accept)
				r.Post("/decline", trainingHandler.Decline)
			})

			// Mailbox
			r.Get("/messages", trainingHandler.ListMessages)
			r.Post("/messages", trainingHandler.Reply)
			r.Get("/messages/unread-count", trainingHandler.UnreadCount)
			r.Post("/messages/{id}/read", trainingHandler.MarkRead)

			// Analytics
			r.Route("/analytics", func(r chi.Router) {
				r.Get("/overview", analyticsHandler.Overview)
				r.Get("/timeseries", analyticsHandler.Timeseries)
				r.Get("/leaderboard", analyticsHandler.Leaderboard)
				r.Get("/top-videos", analyticsHandler.TopVideos)
				r.Get("/trainers", analyticsHandler.Trainers)
				r.Get("/breakdowns", analyticsHandler.Breakdowns)
				r.Get("/students/{id}", analyticsHandler.StudentDetail)
				r.Get("/videos/{id}", analyticsHandler.VideoDetail)
			})
		})

		// DARF staff only
		r.Group(func(r chi.Router) {
			r.Use(mw.RequireAuth)
			r.Use(mw.RequireRole(domain.RoleAdmin))

			r.Route("/admin", func(r chi.Router) {
				r.Get("/clubs", clubHandler.AdminListClubs)
				r.Post("/clubs/{id}/approve", clubHandler.Approve)
				r.Post("/clubs/{id}/suspend", clubHandler.Suspend)
				r.Patch("/clubs/{id}", clubHandler.AdminUpdateClub)
				r.Post("/clubs/{id}/messages", trainingHandler.AdminSendMessage)

				// The DARF library lives here: videos with no club.
				r.Get("/videos", videoHandler.AdminList)
				r.Post("/videos", videoHandler.Create)
				r.Post("/videos/{id}/moderate", videoHandler.Moderate)

				r.Get("/training-requests", trainingHandler.AdminList)
				r.Get("/training-requests/{id}", trainingHandler.AdminGet)
				r.Post("/training-requests/{id}/review", trainingHandler.StartReview)
				r.Post("/training-requests/{id}/quote", trainingHandler.Quote)
				r.Post("/training-requests/{id}/deliver", trainingHandler.Deliver)

				r.Get("/qr-orders", codeHandler.AdminListOrders)
				r.Post("/qr-orders/{id}/pay", codeHandler.AdminPayOrder)

				r.Get("/analytics/overview", analyticsHandler.AdminOverview)
			})
		})
	})

	return r
}
