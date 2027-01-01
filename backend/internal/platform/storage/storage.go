package storage

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound is returned by Head when an object does not exist in storage.
var ErrNotFound = errors.New("storage object not found")

// PresignedRequest describes a signed HTTP upload request returned to the client.
type PresignedRequest struct {
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// ObjectInfo holds metadata returned by Head for a stored object.
type ObjectInfo struct {
	SizeBytes   int64
	ContentType string
}

// Driver abstracts object storage operations for S3-compatible servers and the local mock driver.
type Driver interface {
	PresignPut(ctx context.Context, key, contentType string, sizeBytes int64, expiry time.Duration) (PresignedRequest, error)
	PresignGet(ctx context.Context, key string, expiry time.Duration) (string, time.Time, error)
	Head(ctx context.Context, key string) (ObjectInfo, error)
	Delete(ctx context.Context, key string) error
}
