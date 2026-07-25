package auth

import (
	"github.com/go-chi/chi/v5"

	"github.com/darf/portal/internal/httpx"
)

// RegisterRoutes mounts the public auth endpoints under the given router.
// Signup/login are rate-limited to blunt credential-stuffing.
func (h *Handler) RegisterRoutes(r chi.Router, mw *Middleware) {
	r.Route("/auth", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(httpx.NewRateLimit(30, 10)) // 30/min, burst 10 per IP
			r.Post("/signup", h.Signup)
			r.Post("/login", h.Login)
			r.Post("/refresh", h.Refresh)
		})
		r.Post("/logout", h.Logout)
		r.With(mw.RequireAuth).Get("/me", h.Me)
	})
}
