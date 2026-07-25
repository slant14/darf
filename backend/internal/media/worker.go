package media

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// ProcessingStore is the persistence surface the worker needs. Implemented by
// videos.Repo and wired in main (keeps media free of a videos import).
type ProcessingStore interface {
	// StorageKeyFor returns the master object key for a video.
	StorageKeyFor(ctx context.Context, videoID string) (string, error)
	// MarkReady records probe results and moves the video to 'ready'.
	MarkReady(ctx context.Context, videoID string, durationSeconds int, playbackURL, thumbnailURL string) error
	// MarkFailed records a processing failure reason.
	MarkFailed(ctx context.Context, videoID, reason string) error
}

// Worker processes uploaded videos: probe duration, generate a thumbnail, set
// playback/thumbnail URLs, and mark the video ready. It runs an in-process
// goroutine pool fed by a buffered channel.
type Worker struct {
	storage *Storage
	prober  *Prober
	store   ProcessingStore
	queue   chan string
}

func NewWorker(storage *Storage, prober *Prober, store ProcessingStore, buffer int) *Worker {
	if buffer <= 0 {
		buffer = 64
	}
	return &Worker{
		storage: storage,
		prober:  prober,
		store:   store,
		queue:   make(chan string, buffer),
	}
}

// Start launches n worker goroutines that drain the queue until ctx is done.
func (w *Worker) Start(ctx context.Context, n int) {
	if n <= 0 {
		n = 2
	}
	for i := 0; i < n; i++ {
		go func(id int) {
			for {
				select {
				case <-ctx.Done():
					return
				case videoID := <-w.queue:
					w.process(ctx, videoID)
				}
			}
		}(i)
	}
}

// Enqueue schedules a video for processing. Non-blocking; falls back to a
// synchronous goroutine if the queue is full so nothing is dropped.
func (w *Worker) Enqueue(videoID string) {
	select {
	case w.queue <- videoID:
	default:
		go func() { w.queue <- videoID }()
	}
}

func (w *Worker) process(ctx context.Context, videoID string) {
	log := slog.With("video_id", videoID, "stage", "processing")
	fail := func(reason string, err error) {
		log.Error("processing failed", "reason", reason, "error", err)
		if e := w.store.MarkFailed(ctx, videoID, reason); e != nil {
			log.Error("failed to record failure", "error", e)
		}
	}

	key, err := w.store.StorageKeyFor(ctx, videoID)
	if err != nil {
		fail("could not load video", err)
		return
	}

	// Download master to a temp file for local ffprobe/ffmpeg.
	dir, err := os.MkdirTemp("", "darf-proc-*")
	if err != nil {
		fail("temp dir", err)
		return
	}
	defer os.RemoveAll(dir)

	masterPath := filepath.Join(dir, "master")
	if err := w.downloadTo(ctx, key, masterPath); err != nil {
		fail("download master", err)
		return
	}

	duration, err := w.prober.Duration(ctx, masterPath)
	if err != nil {
		fail("probe duration", err)
		return
	}

	// Thumbnail at ~10% of the way in.
	thumbPath := filepath.Join(dir, "thumb.jpg")
	at := float64(duration) * 0.10
	thumbURL := ""
	if err := w.prober.Thumbnail(ctx, masterPath, thumbPath, at); err != nil {
		log.Warn("thumbnail generation failed; continuing without one", "error", err)
	} else {
		thumbKey := KeyForThumbnail(videoID)
		f, err := os.Open(thumbPath)
		if err == nil {
			if err := w.storage.Put(ctx, thumbKey, "image/jpeg", f); err != nil {
				log.Warn("thumbnail upload failed", "error", err)
			} else {
				thumbURL = w.storage.PublicURL(thumbKey)
			}
			f.Close()
		}
	}

	playbackURL := w.storage.PublicURL(key)
	if err := w.store.MarkReady(ctx, videoID, duration, playbackURL, thumbURL); err != nil {
		fail("mark ready", err)
		return
	}
	log.Info("processing complete", "duration_seconds", duration, "has_thumbnail", thumbURL != "")
}

func (w *Worker) downloadTo(ctx context.Context, key, dstPath string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	rc, err := w.storage.Get(ctx, key)
	if err != nil {
		return err
	}
	defer rc.Close()
	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, rc)
	return err
}
