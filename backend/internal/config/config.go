// Package config loads all runtime configuration from environment variables
// (12-factor). See .env.example for the documented set. godotenv loads a local
// .env in development; in production the process environment is authoritative.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config is the fully-resolved application configuration.
type Config struct {
	Env  string // "development" | "production"
	Addr string // host:port the HTTP server binds to

	DatabaseURL string

	// Auth
	JWTSecret       []byte
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	CookieDomain    string
	CookieSecure    bool

	// CORS
	CORSOrigins []string

	// Object storage (S3-compatible; MinIO in dev)
	S3Endpoint        string // internal endpoint the API uses for server-side ops (e.g. http://minio:9000)
	S3PresignEndpoint string // host-visible endpoint baked into presigned URLs the browser/app use (e.g. http://localhost:9000)
	S3Region          string
	S3Bucket          string
	S3AccessKey       string
	S3SecretKey       string
	S3UsePathStyle    bool          // true for MinIO
	S3PublicURL       string        // base URL browsers/app use to reach objects (e.g. http://localhost:9000/darf)
	PresignExpiry     time.Duration // presigned PUT/GET lifetime

	// Media
	FFprobePath string
	FFmpegPath  string

	// Mobile contract
	AppAPIKey string // X-DARF-App-Key
	// ActivationBaseURL is the deep link a student's QR code encodes; the app
	// opens it and posts the code to /app/activate.
	ActivationBaseURL string

	// Upload limits
	MaxUploadBytes   int64
	MaxDurationSecs  int
	AllowedMimeTypes []string
}

func Load() (*Config, error) {
	// Best-effort: load .env if present. Never fatal if it is missing.
	_ = godotenv.Load()

	c := &Config{
		Env:               getenv("APP_ENV", "development"),
		Addr:              getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:       getenv("DATABASE_URL", "postgres://darf:darf@localhost:5432/darf?sslmode=disable"),
		AccessTokenTTL:    getdur("ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL:   getdur("REFRESH_TOKEN_TTL", 7*24*time.Hour),
		CookieDomain:      getenv("COOKIE_DOMAIN", ""),
		CookieSecure:      getbool("COOKIE_SECURE", false),
		CORSOrigins:       getlist("CORS_ORIGINS", "http://localhost:5173"),
		S3Endpoint:        getenv("S3_ENDPOINT", "http://localhost:9000"),
		S3PresignEndpoint: getenv("S3_PRESIGN_ENDPOINT", getenv("S3_ENDPOINT", "http://localhost:9000")),
		S3Region:          getenv("S3_REGION", "us-east-1"),
		S3Bucket:          getenv("S3_BUCKET", "darf"),
		S3AccessKey:       getenv("S3_ACCESS_KEY", "minioadmin"),
		S3SecretKey:       getenv("S3_SECRET_KEY", "minioadmin"),
		S3UsePathStyle:    getbool("S3_USE_PATH_STYLE", true),
		S3PublicURL:       getenv("S3_PUBLIC_URL", "http://localhost:9000/darf"),
		PresignExpiry:     getdur("PRESIGN_EXPIRY", 15*time.Minute),
		FFprobePath:       getenv("FFPROBE_PATH", "ffprobe"),
		FFmpegPath:        getenv("FFMPEG_PATH", "ffmpeg"),
		AppAPIKey:         getenv("APP_API_KEY", "darf-dev-app-key"),
		ActivationBaseURL: getenv("ACTIVATION_BASE_URL", "https://app.darf.app/activate"),
		MaxUploadBytes:    getint64("MAX_UPLOAD_BYTES", 2*1024*1024*1024), // 2 GiB
		MaxDurationSecs:   int(getint64("MAX_DURATION_SECONDS", 3600)),
		AllowedMimeTypes:  getlist("ALLOWED_MIME_TYPES", "video/mp4,video/quicktime,video/webm"),
	}

	secret := getenv("JWT_SECRET", "")
	if secret == "" {
		if c.Env == "production" {
			return nil, fmt.Errorf("JWT_SECRET is required in production")
		}
		secret = "dev-insecure-jwt-secret-change-me"
	}
	c.JWTSecret = []byte(secret)

	if c.Env == "production" {
		c.CookieSecure = getbool("COOKIE_SECURE", true)
	}

	return c, nil
}

func (c *Config) IsProd() bool { return c.Env == "production" }

func getenv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func getbool(key string, def bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		b, err := strconv.ParseBool(v)
		if err == nil {
			return b
		}
	}
	return def
}

func getint64(key string, def int64) int64 {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err == nil {
			return n
		}
	}
	return def
}

func getdur(key string, def time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		d, err := time.ParseDuration(v)
		if err == nil {
			return d
		}
	}
	return def
}

func getlist(key, def string) []string {
	raw := getenv(key, def)
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
