package storage_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/platform/storage"
)

func TestMemoryDriverPresignPutGetHeadDelete(t *testing.T) {
	ctx := context.Background()
	drv := storage.NewMemoryDriver("http://mock.local")
	key := "team-1/avatar/file-1"

	putReq, err := drv.PresignPut(ctx, key, "image/png", 4, 5*time.Minute)
	if err != nil {
		t.Fatalf("PresignPut: %v", err)
	}

	req := httptest.NewRequest(http.MethodPut, putReq.URL, bytes.NewReader([]byte{0x89, 0x50, 0x4E, 0x47}))
	req.Header.Set("Content-Type", "image/png")
	rec := httptest.NewRecorder()
	drv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	info, err := drv.Head(ctx, key)
	if err != nil {
		t.Fatalf("Head: %v", err)
	}
	if info.SizeBytes != 4 || info.ContentType != "image/png" {
		t.Fatalf("unexpected head info: %+v", info)
	}

	getURL, _, err := drv.PresignGet(ctx, key, 5*time.Minute)
	if err != nil {
		t.Fatalf("PresignGet: %v", err)
	}
	gRec := httptest.NewRecorder()
	drv.ServeHTTP(gRec, httptest.NewRequest(http.MethodGet, getURL, nil))
	if gRec.Code != http.StatusOK || gRec.Body.Len() != 4 {
		t.Fatalf("GET expected 200 with 4 bytes, got %d (%d bytes)", gRec.Code, gRec.Body.Len())
	}

	if err := drv.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := drv.Head(ctx, key); err != storage.ErrNotFound {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
