// Package media owns object storage (S3/MinIO) and ffmpeg-based processing
// (duration probe + thumbnail generation).
package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/darf/portal/internal/config"
)

// Storage wraps two S3 clients: one bound to the internal endpoint for
// server-side operations (head/get/put/download) and a presign client bound to
// the browser-visible endpoint so signatures match the host the client uses.
type Storage struct {
	client        *s3.Client
	presignClient *s3.PresignClient
	bucket        string
	publicBase    string
	presignExpiry time.Duration
}

func NewStorage(cfg *config.Config) *Storage {
	creds := credentials.NewStaticCredentialsProvider(cfg.S3AccessKey, cfg.S3SecretKey, "")
	awsCfg := aws.Config{Region: cfg.S3Region, Credentials: creds}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.S3Endpoint)
		o.UsePathStyle = cfg.S3UsePathStyle
	})
	presignBase := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.S3PresignEndpoint)
		o.UsePathStyle = cfg.S3UsePathStyle
	})

	return &Storage{
		client:        client,
		presignClient: s3.NewPresignClient(presignBase),
		bucket:        cfg.S3Bucket,
		publicBase:    strings.TrimRight(cfg.S3PublicURL, "/"),
		presignExpiry: cfg.PresignExpiry,
	}
}

// publicReadPolicy grants anonymous GetObject on the whole bucket so that
// thumbnail_url / playback_url resolve as plain URLs in the browser and the
// mobile app. This is a local-development convenience: in front of a real
// deployment the bucket stays private and objects are served through a CDN.
const publicReadPolicy = `{
  "Version": "2012-10-17",
  "Statement": [{
    "Effect": "Allow",
    "Principal": {"AWS": ["*"]},
    "Action": ["s3:GetObject"],
    "Resource": ["arn:aws:s3:::%s/*"]
  }]
}`

// EnsureBucket creates the configured bucket if it is missing and applies the
// public-read policy. Running it on API boot keeps the stack to four services —
// no separate one-shot container is needed to prepare storage.
func (s *Storage) EnsureBucket(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.bucket)})
	if err != nil {
		if _, cerr := s.client.CreateBucket(ctx, &s3.CreateBucketInput{
			Bucket: aws.String(s.bucket),
		}); cerr != nil {
			// A concurrent boot may have won the race; treat "already there" as success.
			var owned *s3types.BucketAlreadyOwnedByYou
			var exists *s3types.BucketAlreadyExists
			if !errors.As(cerr, &owned) && !errors.As(cerr, &exists) {
				return fmt.Errorf("create bucket %q: %w", s.bucket, cerr)
			}
		}
	}

	if _, err := s.client.PutBucketPolicy(ctx, &s3.PutBucketPolicyInput{
		Bucket: aws.String(s.bucket),
		Policy: aws.String(fmt.Sprintf(publicReadPolicy, s.bucket)),
	}); err != nil {
		return fmt.Errorf("set bucket policy on %q: %w", s.bucket, err)
	}
	return nil
}

// PresignPut returns a presigned PUT URL the client uploads bytes to directly.
func (s *Storage) PresignPut(ctx context.Context, key, contentType string) (string, error) {
	req, err := s.presignClient.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	}, s3.WithPresignExpires(s.presignExpiry))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

// PublicURL returns the browser/app-visible URL for a stored object.
func (s *Storage) PublicURL(key string) string {
	return s.publicBase + "/" + strings.TrimLeft(key, "/")
}

// Head returns object size and content type, or an error if it does not exist.
func (s *Storage) Head(ctx context.Context, key string) (size int64, contentType string, err error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return 0, "", err
	}
	ct := ""
	if out.ContentType != nil {
		ct = *out.ContentType
	}
	size = aws.ToInt64(out.ContentLength)
	return size, ct, nil
}

// Get returns a reader for the object; caller must close it.
func (s *Storage) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, err
	}
	return out.Body, nil
}

// Put uploads bytes to a key (used for generated thumbnails).
func (s *Storage) Put(ctx context.Context, key, contentType string, body io.Reader) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
		Body:        body,
	})
	return err
}

// Delete removes an object (best-effort; missing keys are not an error).
func (s *Storage) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	return err
}

// KeyForMaster / KeyForThumbnail build deterministic object keys.
func KeyForMaster(videoID, ext string) string {
	if ext == "" {
		ext = ".mp4"
	}
	return fmt.Sprintf("videos/%s/master%s", videoID, ext)
}

func KeyForThumbnail(videoID string) string {
	return fmt.Sprintf("videos/%s/thumbnail.jpg", videoID)
}

// KeyForRequestMaster is the equivalent for the reference video a club records
// when asking for a custom exercise. Keeping requests under their own prefix
// keeps them out of the published-video namespace.
func KeyForRequestMaster(requestID, ext string) string {
	if ext == "" {
		ext = ".mp4"
	}
	return fmt.Sprintf("requests/%s/master%s", requestID, ext)
}

// thumbnailKeyFor derives the thumbnail key from a master key, so the worker
// serves videos and training requests without knowing which is which.
func thumbnailKeyFor(masterKey string) string {
	if i := strings.LastIndex(masterKey, "/"); i >= 0 {
		return masterKey[:i] + "/thumbnail.jpg"
	}
	return masterKey + ".thumbnail.jpg"
}
