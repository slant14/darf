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
	"github.com/darf/portal/internal/config"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
	"github.com/darf/portal/internal/instructors"
	"github.com/darf/portal/internal/media"
	"github.com/darf/portal/internal/store"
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
	instructorRepo := instructors.NewRepo(st.Pool)
	videoRepo := videos.NewRepo(st.Pool)
	analyticsRepo := analytics.NewRepo(st.Pool)

	// Media: storage + probe + processing worker
	storage := media.NewStorage(cfg)
	// Best-effort: the API stays useful (auth, analytics reads) even if object
	// storage is down, so a failure here is logged rather than fatal.
	if err := storage.EnsureBucket(ctx); err != nil {
		slog.Warn("could not prepare object storage bucket", "error", err)
	}
	prober := media.NewProber(cfg.FFprobePath, cfg.FFmpegPath)
	worker := media.NewWorker(storage, prober, videoRepo, 128)
	worker.Start(ctx, 2)

	// Auth
	authenticator := auth.NewAuthenticator(cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	authOpts := auth.Options{CookieSecure: cfg.CookieSecure, CookieDomain: cfg.CookieDomain}
	authService := auth.NewService(authenticator, instructorRepo, authOpts)
	authHandler := auth.NewHandler(authService, authenticator, authOpts)
	mw := auth.NewMiddleware(authenticator)

	// Services + handlers
	analyticsService := analytics.NewService(analyticsRepo)
	analyticsHandler := analytics.NewHandler(analyticsService)
	instructorHandler := instructors.NewHandler(instructorRepo)
	videoHandler := videos.NewHandler(videoRepo, storage, worker, videos.UploadLimits{
		MaxBytes: cfg.MaxUploadBytes, MaxDuration: cfg.MaxDurationSecs, AllowedMIME: cfg.AllowedMimeTypes,
	})
	appHandler := app.NewHandler(videoRepo, instructorRepo, analyticsService, cfg.AppAPIKey)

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

		// Authenticated: self profile & password (allowed while pending)
		r.Group(func(r chi.Router) {
			r.Use(mw.RequireAuth)
			r.Get("/me/profile", instructorHandler.GetProfile)
			r.Patch("/me/profile", instructorHandler.UpdateProfile)
			r.Post("/me/password", instructorHandler.ChangePassword)
		})

		// Authenticated + active: videos + analytics
		r.Group(func(r chi.Router) {
			r.Use(mw.RequireAuth)
			r.Use(mw.RequireActive)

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

			r.Route("/analytics", func(r chi.Router) {
				r.Get("/overview", analyticsHandler.Overview)
				r.Get("/timeseries", analyticsHandler.Timeseries)
				r.Get("/top-videos", analyticsHandler.TopVideos)
				r.Get("/audience", analyticsHandler.Audience)
				r.Get("/videos/{id}", analyticsHandler.VideoDetail)
			})
		})

		// Admin only
		r.Group(func(r chi.Router) {
			r.Use(mw.RequireAuth)
			r.Use(mw.RequireRole(domain.RoleAdmin))

			r.Route("/admin", func(r chi.Router) {
				r.Get("/instructors", instructorHandler.AdminList)
				r.Post("/instructors/{id}/approve", instructorHandler.Approve)
				r.Post("/instructors/{id}/suspend", instructorHandler.Suspend)
				r.Patch("/instructors/{id}", instructorHandler.AdminUpdate)

				r.Get("/videos", videoHandler.AdminList)
				r.Post("/videos/{id}/moderate", videoHandler.Moderate)

				r.Get("/analytics/overview", analyticsHandler.AdminOverview)
			})
		})
	})

	return r
}
