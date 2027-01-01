package storage

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type memObject struct {
	data        []byte
	contentType string
}

// MemoryDriver is an in-memory storage driver for tests and cmd/mock.
// It issues HMAC-signed URLs under /mock-storage/{key} and provides an HTTP handler
// that accepts direct browser PUT uploads and GET downloads.
type MemoryDriver struct {
	mu      sync.RWMutex
	objects map[string]memObject
	baseURL string
	secret  []byte
}

// NewMemoryDriver creates an in-memory storage driver whose signed URLs point to baseURL/mock-storage/...
func NewMemoryDriver(baseURL string) *MemoryDriver {
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	return &MemoryDriver{
		objects: make(map[string]memObject),
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		secret:  secret,
	}
}

func (d *MemoryDriver) sign(method, key string, exp int64) string {
	mac := hmac.New(sha256.New, d.secret)
	_, _ = fmt.Fprintf(mac, "%s:%s:%d", method, key, exp)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (d *MemoryDriver) verify(method, key string, expStr, sig string) bool {
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().UTC().Unix() > exp {
		return false
	}
	expected := d.sign(method, key, exp)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1
}

func (d *MemoryDriver) buildURL(method, key string, expiresAt time.Time) string {
	exp := expiresAt.Unix()
	q := url.Values{
		"expires": {strconv.FormatInt(exp, 10)},
		"sig":     {d.sign(method, key, exp)},
	}
	return d.baseURL + "/mock-storage/" + key + "?" + q.Encode()
}

func (d *MemoryDriver) PresignPut(_ context.Context, key, contentType string, _ int64, expiry time.Duration) (PresignedRequest, error) {
	if expiry <= 0 {
		expiry = 5 * time.Minute
	}
	exp := time.Now().UTC().Add(expiry)
	headers := map[string]string{}
	if strings.TrimSpace(contentType) != "" {
		headers["Content-Type"] = contentType
	}
	return PresignedRequest{
		URL:       d.buildURL(http.MethodPut, key, exp),
		Method:    http.MethodPut,
		Headers:   headers,
		ExpiresAt: exp,
	}, nil
}

func (d *MemoryDriver) PresignGet(_ context.Context, key string, expiry time.Duration) (string, time.Time, error) {
	if expiry <= 0 {
		expiry = 15 * time.Minute
	}
	exp := time.Now().UTC().Add(expiry)
	return d.buildURL(http.MethodGet, key, exp), exp, nil
}

func (d *MemoryDriver) Head(_ context.Context, key string) (ObjectInfo, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	obj, ok := d.objects[key]
	if !ok {
		return ObjectInfo{}, ErrNotFound
	}
	return ObjectInfo{
		SizeBytes:   int64(len(obj.data)),
		ContentType: obj.contentType,
	}, nil
}

func (d *MemoryDriver) Delete(_ context.Context, key string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.objects, key)
	return nil
}

// PutDirect writes an object directly into memory (convenient in unit tests).
func (d *MemoryDriver) PutDirect(key, contentType string, data []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	d.objects[key] = memObject{data: cp, contentType: contentType}
}

// ServeHTTP handles signed PUT and GET requests under /mock-storage/{key...}.
func (d *MemoryDriver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const prefix = "/mock-storage/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.NotFound(w, r)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, prefix)
	if key == "" {
		http.Error(w, "missing key", http.StatusBadRequest)
		return
	}

	expStr := r.URL.Query().Get("expires")
	sig := r.URL.Query().Get("sig")
	if !d.verify(r.Method, key, expStr, sig) {
		http.Error(w, "invalid or expired signature", http.StatusForbidden)
		return
	}

	switch r.Method {
	case http.MethodPut:
		// Limit mock uploads to 20 MB to avoid unbounded memory use.
		data, err := io.ReadAll(io.LimitReader(r.Body, 20<<20))
		if err != nil {
			http.Error(w, "failed to read upload", http.StatusBadRequest)
			return
		}
		ct := strings.TrimSpace(r.Header.Get("Content-Type"))
		if ct == "" {
			ct = http.DetectContentType(data)
		}
		d.PutDirect(key, ct, data)
		w.WriteHeader(http.StatusOK)

	case http.MethodGet:
		d.mu.RLock()
		obj, ok := d.objects[key]
		d.mu.RUnlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		if obj.contentType != "" {
			w.Header().Set("Content-Type", obj.contentType)
		}
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(obj.data)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
