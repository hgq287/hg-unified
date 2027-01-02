package storage

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3Config holds connection settings for an S3-compatible object store (RustFS, AWS S3, R2).
type S3Config struct {
	Endpoint       string
	PublicEndpoint string
	Region         string
	Bucket         string
	AccessKey      string
	SecretKey      string
	UsePathStyle   bool
}

// S3Driver talks to S3-compatible storage using minio-go as a generic S3 client.
// When PublicEndpoint differs from Endpoint (for example s3:9000 vs localhost:9000 in Docker),
// presigned URLs are generated with a dedicated client bound to PublicEndpoint so signatures match the browser host.
type S3Driver struct {
	client        *minio.Client
	presignClient *minio.Client
	bucket        string
}

// NewS3Driver initializes an S3-compatible storage driver.
func NewS3Driver(cfg S3Config) (*S3Driver, error) {
	if strings.TrimSpace(cfg.Endpoint) == "" {
		return nil, fmt.Errorf("s3 endpoint is required")
	}
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, fmt.Errorf("s3 bucket is required")
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "us-east-1"
	}

	client, err := newS3Client(cfg.Endpoint, region, cfg.AccessKey, cfg.SecretKey, cfg.UsePathStyle)
	if err != nil {
		return nil, fmt.Errorf("init s3 client: %w", err)
	}

	presignClient := client
	pub := strings.TrimSpace(cfg.PublicEndpoint)
	if pub != "" && pub != strings.TrimSpace(cfg.Endpoint) {
		presignClient, err = newS3Client(pub, region, cfg.AccessKey, cfg.SecretKey, cfg.UsePathStyle)
		if err != nil {
			return nil, fmt.Errorf("init s3 presign client: %w", err)
		}
	}

	return &S3Driver{
		client:        client,
		presignClient: presignClient,
		bucket:        strings.TrimSpace(cfg.Bucket),
	}, nil
}

func newS3Client(rawEndpoint, region, accessKey, secretKey string, usePathStyle bool) (*minio.Client, error) {
	ep := strings.TrimSpace(rawEndpoint)
	secure := false
	if strings.HasPrefix(ep, "https://") {
		secure = true
		ep = strings.TrimPrefix(ep, "https://")
	} else if strings.HasPrefix(ep, "http://") {
		secure = false
		ep = strings.TrimPrefix(ep, "http://")
	}
	ep = strings.TrimRight(ep, "/")

	lookup := minio.BucketLookupAuto
	if usePathStyle {
		lookup = minio.BucketLookupPath
	}

	return minio.New(ep, &minio.Options{
		Creds:        credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure:       secure,
		Region:       region,
		BucketLookup: lookup,
	})
}

func (d *S3Driver) PresignPut(ctx context.Context, key, contentType string, _ int64, expiry time.Duration) (PresignedRequest, error) {
	if expiry <= 0 {
		expiry = 5 * time.Minute
	}
	headers := http.Header{}
	if strings.TrimSpace(contentType) != "" {
		headers.Set("Content-Type", contentType)
	}
	u, err := d.presignClient.PresignHeader(ctx, http.MethodPut, d.bucket, key, expiry, nil, headers)
	if err != nil {
		return PresignedRequest{}, fmt.Errorf("presign put: %w", err)
	}
	outHeaders := map[string]string{}
	if strings.TrimSpace(contentType) != "" {
		outHeaders["Content-Type"] = contentType
	}
	return PresignedRequest{
		URL:       u.String(),
		Method:    http.MethodPut,
		Headers:   outHeaders,
		ExpiresAt: time.Now().UTC().Add(expiry),
	}, nil
}

func (d *S3Driver) PresignGet(ctx context.Context, key string, expiry time.Duration) (string, time.Time, error) {
	if expiry <= 0 {
		expiry = 15 * time.Minute
	}
	u, err := d.presignClient.PresignedGetObject(ctx, d.bucket, key, expiry, url.Values{})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("presign get: %w", err)
	}
	return u.String(), time.Now().UTC().Add(expiry), nil
}

func (d *S3Driver) Head(ctx context.Context, key string) (ObjectInfo, error) {
	info, err := d.client.StatObject(ctx, d.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		errResp := minio.ToErrorResponse(err)
		if errResp.StatusCode == http.StatusNotFound || errResp.Code == "NoSuchKey" || errResp.Code == "NotFound" {
			return ObjectInfo{}, ErrNotFound
		}
		return ObjectInfo{}, fmt.Errorf("stat object: %w", err)
	}
	return ObjectInfo{
		SizeBytes:   info.Size,
		ContentType: info.ContentType,
	}, nil
}

func (d *S3Driver) Delete(ctx context.Context, key string) error {
	if err := d.client.RemoveObject(ctx, d.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		errResp := minio.ToErrorResponse(err)
		if errResp.StatusCode == http.StatusNotFound || errResp.Code == "NoSuchKey" {
			return nil
		}
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}
