package app

import "github.com/go-chi/chi/v5"

// RegisterRoutes mounts the mobile contract under /app, all guarded by the
// static app API key.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/app", func(r chi.Router) {
		r.Use(h.RequireAppKey)
		r.Get("/content", h.Content)
		r.Get("/instructors/{id}", h.InstructorProfile)
		r.Post("/events", h.Events)
	})
}
