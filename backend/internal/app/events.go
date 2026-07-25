package app

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/darf/portal/internal/analytics"
	"github.com/darf/portal/internal/domain"
	"github.com/darf/portal/internal/httpx"
)

type eventReq struct {
	VideoID         string  `json:"video_id"`
	Type            string  `json:"type"`
	SessionID       *string `json:"session_id"`
	PositionSeconds *int    `json:"position_seconds"`
	WatchSeconds    *int    `json:"watch_seconds"`
	Value           *int    `json:"value"`
	ClientEventID   *string `json:"client_event_id"`
	OccurredAt      string  `json:"occurred_at"`
}

type eventsReq struct {
	AppUserID string     `json:"app_user_id"`
	Platform  *string    `json:"platform"`
	Language  *string    `json:"language"`
	Country   *string    `json:"country"`
	Events    []eventReq `json:"events"`
}

// Events ingests a batch of analytics events (the analytics source). Batches are
// accepted for offline buffering and deduped on client_event_id.
func (h *Handler) Events(w http.ResponseWriter, r *http.Request) {
	var req eventsReq
	if err := httpx.DecodeJSON(w, r, &req, 4*1024*1024); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if strings.TrimSpace(req.AppUserID) == "" {
		httpx.WriteError(w, r, httpx.ErrValidation("app_user_id is required"))
		return
	}
	if len(req.Events) == 0 {
		httpx.WriteError(w, r, httpx.ErrValidation("events must not be empty"))
		return
	}
	if len(req.Events) > h.maxBatchSize {
		httpx.WriteError(w, r, httpx.ErrValidation("batch too large"))
		return
	}

	batch := analytics.Batch{AppUserID: req.AppUserID, Country: req.Country}
	if req.Platform != nil {
		p := domain.Platform(*req.Platform)
		if !p.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid platform"))
			return
		}
		batch.Platform = &p
	}
	if req.Language != nil {
		l := domain.Language(*req.Language)
		if !l.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid language"))
			return
		}
		batch.Language = &l
	}

	batch.Events = make([]analytics.BatchEvent, 0, len(req.Events))
	for i, e := range req.Events {
		et := domain.EventType(e.Type)
		if !et.Valid() {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid event type at index "+strconv.Itoa(i)))
			return
		}
		if strings.TrimSpace(e.VideoID) == "" {
			httpx.WriteError(w, r, httpx.ErrValidation("video_id is required at index "+strconv.Itoa(i)))
			return
		}
		occurred, err := time.Parse(time.RFC3339, e.OccurredAt)
		if err != nil {
			httpx.WriteError(w, r, httpx.ErrValidation("invalid occurred_at at index "+strconv.Itoa(i)))
			return
		}
		if et == domain.EventRating && (e.Value == nil || *e.Value < 1 || *e.Value > 5) {
			httpx.WriteError(w, r, httpx.ErrValidation("rating value must be 1..5 at index "+strconv.Itoa(i)))
			return
		}
		batch.Events = append(batch.Events, analytics.BatchEvent{
			VideoID: e.VideoID, Type: et, SessionID: e.SessionID,
			PositionSeconds: e.PositionSeconds, WatchSeconds: e.WatchSeconds,
			Value: e.Value, ClientEventID: e.ClientEventID, OccurredAt: occurred,
		})
	}

	accepted, err := h.analytics.Ingest(r.Context(), batch)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusAccepted, map[string]any{
		"received": len(req.Events),
		"accepted": accepted,
	})
}
