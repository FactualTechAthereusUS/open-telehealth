// Package storage is a thin S3 wrapper for message attachments: it presigns
// browser-direct uploads (PUT) and short-lived reads (GET), and validates the
// upload allowlist. Raw file bytes never touch the API server.
package storage

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// ErrUploadRejected is returned by ValidateUpload for a disallowed type or an
// oversized file (e.g. video/*, or > UploadMaxBytes).
var ErrUploadRejected = errors.New("upload rejected")

const presignTTL = 15 * time.Minute

// Store presigns S3 operations. Kept as an interface so callers depend on the
// small surface, not the SDK (Strategy pattern, mirrors messaging.EmailProvider).
type Store interface {
	// PresignPut returns a URL the browser can PUT the file to directly.
	PresignPut(ctx context.Context, key, contentType string) (string, error)
	// PresignGet returns a short-lived URL to view/download a stored object.
	PresignGet(ctx context.Context, key string) (string, error)
	// ValidateUpload enforces the allowlist + size cap and returns the coarse
	// attachment kind (image | pdf | doc). Rejects video/* and anything else.
	ValidateUpload(contentType string, size int64) (kind string, err error)
}

type s3Store struct {
	presign  *s3.PresignClient
	bucket   string
	maxBytes int64
}

// Config carries what NewStore needs (built from config.StorageConfig).
type Config struct {
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	Endpoint        string // optional; for S3-compatible dev (MinIO/LocalStack)
	MaxBytes        int64
}

// NewStore builds an S3-backed Store. Static credentials from config; if Endpoint
// is set it is used (path-style) for S3-compatible backends.
func NewStore(cfg Config) Store {
	awsCfg := aws.Config{
		Region:      cfg.Region,
		Credentials: credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
	}
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
			o.UsePathStyle = true
		}
	})
	return &s3Store{
		presign:  s3.NewPresignClient(client),
		bucket:   cfg.Bucket,
		maxBytes: cfg.MaxBytes,
	}
}

func (s *s3Store) PresignPut(ctx context.Context, key, contentType string) (string, error) {
	req, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	}, s3.WithPresignExpires(presignTTL))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

func (s *s3Store) PresignGet(ctx context.Context, key string) (string, error) {
	req, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(presignTTL))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

// allowlist maps an accepted content type to its coarse kind. Everything not here
// (notably video/*) is rejected.
var allowlist = map[string]string{
	"image/png":          "image",
	"image/jpeg":         "image",
	"image/webp":         "image",
	"image/gif":          "image",
	"application/pdf":    "pdf",
	"application/msword": "doc",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": "doc",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":       "doc",
	"application/vnd.ms-excel": "doc",
	"text/plain":               "doc",
	"text/csv":                 "doc",
}

func (s *s3Store) ValidateUpload(contentType string, size int64) (string, error) {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if i := strings.IndexByte(ct, ';'); i >= 0 { // strip "; charset=..."
		ct = strings.TrimSpace(ct[:i])
	}
	if size <= 0 || (s.maxBytes > 0 && size > s.maxBytes) {
		return "", ErrUploadRejected
	}
	kind, ok := allowlist[ct]
	if !ok {
		return "", ErrUploadRejected
	}
	return kind, nil
}
