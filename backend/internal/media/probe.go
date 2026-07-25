package media

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Prober shells out to ffprobe/ffmpeg for duration and thumbnails.
type Prober struct {
	ffprobe string
	ffmpeg  string
}

func NewProber(ffprobePath, ffmpegPath string) *Prober {
	return &Prober{ffprobe: ffprobePath, ffmpeg: ffmpegPath}
}

// Duration returns the media duration in whole seconds.
func (p *Prober) Duration(ctx context.Context, path string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.ffprobe,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("ffprobe: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	secs, err := strconv.ParseFloat(strings.TrimSpace(out.String()), 64)
	if err != nil {
		return 0, fmt.Errorf("parse duration %q: %w", out.String(), err)
	}
	return int(math.Round(secs)), nil
}

// Thumbnail extracts a single JPEG frame at atSeconds into outPath.
func (p *Prober) Thumbnail(ctx context.Context, srcPath, outPath string, atSeconds float64) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if atSeconds < 0 {
		atSeconds = 0
	}
	cmd := exec.CommandContext(ctx, p.ffmpeg,
		"-ss", strconv.FormatFloat(atSeconds, 'f', 2, 64),
		"-i", srcPath,
		"-frames:v", "1",
		"-vf", "scale=640:-2",
		"-q:v", "3",
		"-y", outPath,
	)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg thumbnail: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	return nil
}
