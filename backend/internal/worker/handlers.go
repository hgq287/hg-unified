package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
)

// Built-in background job kinds.
const (
	JobKindEmailWelcome    = "email.welcome"
	JobKindWebhookDispatch = "webhook.dispatch"
	JobKindTokenCleanup    = "token.cleanup"
)

// WelcomeEmailPayload is the JSON payload for email.welcome jobs.
type WelcomeEmailPayload struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
}

// WebhookPayload is the JSON payload for webhook.dispatch jobs.
type WebhookPayload struct {
	URL     string            `json:"url"`
	Event   string            `json:"event"`
	Data    map[string]any    `json:"data"`
	Headers map[string]string `json:"headers,omitempty"`
}

// RegisterDefaultHandlers wires the starter handlers (email.welcome, webhook.dispatch, token.cleanup).
func RegisterDefaultHandlers(
	r *Runner,
	log *slog.Logger,
	tokens domain.RefreshTokenRepository,
	oauth domain.OAuthRepository,
) {
	if log == nil {
		log = slog.Default()
	}

	r.Register(JobKindEmailWelcome, NewWelcomeEmailHandler(log))
	r.Register(JobKindWebhookDispatch, NewWebhookHandler(&http.Client{Timeout: 10 * time.Second}))
	r.Register(JobKindTokenCleanup, NewTokenCleanupHandler(log, tokens, oauth))
}

// NewWelcomeEmailHandler logs a welcome email as a drop-in hook for SMTP, Resend, or SES.
func NewWelcomeEmailHandler(log *slog.Logger) HandlerFunc {
	return func(_ context.Context, payload []byte) error {
		var p WelcomeEmailPayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return fmt.Errorf("invalid welcome email payload: %w", err)
		}
		if strings.TrimSpace(p.Email) == "" {
			return fmt.Errorf("welcome email payload is missing email")
		}
		log.Info("sending welcome email", "user_id", p.UserID, "email", p.Email, "name", p.Name)
		return nil
	}
}

// NewWebhookHandler sends a JSON HTTP POST request and fails on non-2xx responses so retries kick in.
func NewWebhookHandler(client *http.Client) HandlerFunc {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return func(ctx context.Context, payload []byte) error {
		var p WebhookPayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return fmt.Errorf("invalid webhook payload: %w", err)
		}
		if strings.TrimSpace(p.URL) == "" {
			return fmt.Errorf("webhook payload is missing url")
		}

		body, err := json.Marshal(map[string]any{
			"event": p.Event,
			"data":  p.Data,
		})
		if err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.URL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		for k, v := range p.Headers {
			req.Header.Set(k, v)
		}

		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("webhook returned status %d", resp.StatusCode)
		}
		return nil
	}
}

// NewTokenCleanupHandler removes expired/revoked refresh tokens and expired OAuth auth codes.
func NewTokenCleanupHandler(log *slog.Logger, tokens domain.RefreshTokenRepository, oauth domain.OAuthRepository) HandlerFunc {
	return func(ctx context.Context, _ []byte) error {
		now := time.Now().UTC()
		var removedTokens, removedCodes int64
		if tokens != nil {
			n, err := tokens.DeleteExpired(ctx, now)
			if err != nil {
				return err
			}
			removedTokens = n
		}
		if oauth != nil {
			n, err := oauth.DeleteExpiredAuthCodes(ctx, now)
			if err != nil {
				return err
			}
			removedCodes = n
		}
		log.Info("token cleanup finished", "removed_refresh_tokens", removedTokens, "removed_auth_codes", removedCodes)
		return nil
	}
}
