package mailer_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hgq287/hg-unified/backend/internal/platform/mailer"
)

func TestTemplatesAndLogMailer(t *testing.T) {
	m := mailer.NewLogMailer(nil)

	reset := mailer.PasswordResetMessage("user@example.com", "Alice", "http://localhost:5173", "tok-123")
	if !strings.Contains(reset.TextBody, "http://localhost:5173/reset-password?token=tok-123") {
		t.Fatalf("unexpected reset text body: %s", reset.TextBody)
	}
	if err := m.Send(context.Background(), reset); err != nil {
		t.Fatalf("LogMailer.Send reset: %v", err)
	}

	verify := mailer.VerifyEmailMessage("user@example.com", "Alice", "http://localhost:5173/", "ver-456")
	if !strings.Contains(verify.HTMLBody, "http://localhost:5173/verify-email?token=ver-456") {
		t.Fatalf("unexpected verify html body: %s", verify.HTMLBody)
	}
	if err := m.Send(context.Background(), verify); err != nil {
		t.Fatalf("LogMailer.Send verify: %v", err)
	}
}
