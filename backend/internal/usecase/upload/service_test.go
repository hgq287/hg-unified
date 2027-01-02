package upload_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/storage"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	uploaduc "github.com/hgq287/hg-unified/backend/internal/usecase/upload"
)

func TestUploadFlowValidationAndIsolation(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	drv := storage.NewMemoryDriver("http://mock.local")
	svc := uploaduc.NewService(store.FileRepo(), drv)
	ctx := context.Background()

	teamA := domain.MustTeamScope("personal-" + memory.DemoUserID)
	teamB := domain.MustTeamScope("personal-" + memory.SecondUserID)

	// Reject unsupported content type and oversize avatar.
	if _, err := svc.StartUpload(ctx, teamA, memory.DemoUserID, uploaduc.StartUploadInput{
		Purpose:     uploaduc.PurposeAvatar,
		ContentType: "application/pdf",
		SizeBytes:   128,
	}); err == nil {
		t.Fatal("expected unsupported content type to fail")
	}
	if _, err := svc.StartUpload(ctx, teamA, memory.DemoUserID, uploaduc.StartUploadInput{
		Purpose:     uploaduc.PurposeAvatar,
		ContentType: "image/png",
		SizeBytes:   5 * 1024 * 1024,
	}); err == nil {
		t.Fatal("expected oversize avatar to fail")
	}

	payload := []byte("fake-png-binary-content")
	started, err := svc.StartUpload(ctx, teamA, memory.DemoUserID, uploaduc.StartUploadInput{
		Purpose:     uploaduc.PurposeAvatar,
		ContentType: "image/png",
		SizeBytes:   int64(len(payload)),
	})
	if err != nil {
		t.Fatalf("start upload: %v", err)
	}

	// Completing before uploading bytes fails.
	if _, err := svc.CompleteUpload(ctx, teamA, memory.DemoUserID, started.File.ID); err == nil {
		t.Fatal("expected complete before PUT to fail")
	}

	// Execute signed PUT against the memory storage HTTP handler.
	putReq := httptest.NewRequest(http.MethodPut, started.Upload.URL, bytes.NewReader(payload))
	for k, v := range started.Upload.Headers {
		putReq.Header.Set(k, v)
	}
	putRec := httptest.NewRecorder()
	drv.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on signed PUT, got %d: %s", putRec.Code, putRec.Body.String())
	}

	// Complete upload verifies size & type and marks ready.
	ready, err := svc.CompleteUpload(ctx, teamA, memory.DemoUserID, started.File.ID)
	if err != nil || ready.Status != domain.FileStatusReady {
		t.Fatalf("complete upload: %+v err=%v", ready, err)
	}

	// Team A can get a signed download URL, while Team B gets 404.
	dl, err := svc.GetDownloadURL(ctx, teamA, ready.ID)
	if err != nil || dl.URL == "" {
		t.Fatalf("get download URL: %+v err=%v", dl, err)
	}
	_, err = svc.GetDownloadURL(ctx, teamB, ready.ID)
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindNotFound {
		t.Fatalf("expected cross-team file access to return 404, got %v", err)
	}

	// CleanupStalePending removes old pending uploads.
	stale, err := svc.StartUpload(ctx, teamA, memory.DemoUserID, uploaduc.StartUploadInput{
		Purpose:     uploaduc.PurposeAvatar,
		ContentType: "image/jpeg",
		SizeBytes:   32,
	})
	if err != nil {
		t.Fatalf("start stale upload: %v", err)
	}
	removed, err := svc.CleanupStalePending(ctx, time.Now().UTC().Add(time.Minute))
	if err != nil || removed != 1 {
		t.Fatalf("expected 1 stale upload cleaned up, got %d err=%v", removed, err)
	}
	if _, err := store.FileRepo().FindByID(ctx, teamA, stale.File.ID); err == nil {
		t.Fatal("expected stale upload to be deleted")
	}
}
