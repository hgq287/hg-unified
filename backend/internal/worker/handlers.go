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
	"github.com/hgq287/hg-unified/backend/internal/platform/mailer"
	"github.com/hgq287/hg-unified/backend/internal/platform/storage"
)

const (
	JobKindEmailWelcome       = "email.welcome"
	JobKindEmailPasswordReset = "email.password_reset"
	JobKindEmailVerify        = "email.verify"
	JobKindWebhook            = "webhook.deliver"
	JobKindEmailTeamInvite    = "email.team_invite"
	JobKindUploadsCleanup     = "uploads.cleanup"
	JobKindTokenCleanup       = "token.cleanup"
)

// WelcomeEmailPayload is stored in background_jobs.payload for welcome emails.
type WelcomeEmailPayload struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
}

// TeamInviteEmailPayload is stored in background_jobs.payload for team invite emails.
type TeamInviteEmailPayload struct {
	InviteID string `json:"invite_id"`
	TeamID   string `json:"team_id"`
	TeamName string `json:"team_name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Token    string `json:"token"`
}

// AuthEmailPayload is stored in background_jobs.payload for password reset and email verify emails.
type AuthEmailPayload struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Token  string `json:"token"`
}

// WebhookPayload is stored in background_jobs.payload for outgoing webhooks.
type WebhookPayload struct {
	URL     string            `json:"url"`
	Event   string            `json:"event"`
	Data    any               `json:"data"`
	Headers map[string]string `json:"headers,omitempty"`
}

// HandlerDeps holds dependencies for registering default background job handlers.
type HandlerDeps struct {
	Logger     *slog.Logger
	Mailer     mailer.Mailer
	WebURL     string
	Tokens     domain.RefreshTokenRepository
	AuthTokens domain.AuthTokenRepository
	OAuth      domain.OAuthRepository
	Files      domain.FileRepository
	Storage    storage.Driver
}

// RegisterDefaultHandlers registers email, webhook, and token cleanup handlers on the runner.
func RegisterDefaultHandlers(runner *Runner, deps HandlerDeps) {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	if deps.Mailer == nil {
		deps.Mailer = mailer.NewLogMailer(deps.Logger)
	}
	runner.Register(JobKindEmailWelcome, NewWelcomeEmailHandler(deps.Mailer, deps.WebURL))
	runner.Register(JobKindEmailPasswordReset, NewPasswordResetEmailHandler(deps.Mailer, deps.WebURL))
	runner.Register(JobKindEmailVerify, NewVerifyEmailHandler(deps.Mailer, deps.WebURL))
	runner.Register(JobKindWebhook, NewWebhookHandler(nil))
	runner.Register(JobKindEmailTeamInvite, NewTeamInviteEmailHandler(deps.Mailer, deps.WebURL))
	runner.Register(JobKindUploadsCleanup, NewUploadsCleanupHandler(deps.Logger, deps.Files, deps.Storage))
	runner.Register(JobKindTokenCleanup, NewTokenCleanupHandler(deps.Logger, deps.Tokens, deps.AuthTokens, deps.OAuth))
}

// NewWelcomeEmailHandler renders and delivers a welcome email via the configured Mailer.
func NewWelcomeEmailHandler(m mailer.Mailer, webURL string) HandlerFunc {
	return func(ctx context.Context, payload []byte) error {
		var p WelcomeEmailPayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return fmt.Errorf("invalid welcome email payload: %w", err)
		}
		if strings.TrimSpace(p.Email) == "" {
			return fmt.Errorf("welcome email payload is missing email")
		}
		return m.Send(ctx, mailer.WelcomeMessage(p.Email, p.Name, webURL))
	}
}

// NewPasswordResetEmailHandler renders and delivers a password reset email via the configured Mailer.
func NewPasswordResetEmailHandler(m mailer.Mailer, webURL string) HandlerFunc {
	return func(ctx context.Context, payload []byte) error {
		var p AuthEmailPayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return fmt.Errorf("invalid password reset email payload: %w", err)
		}
		if strings.TrimSpace(p.Email) == "" || strings.TrimSpace(p.Token) == "" {
			return fmt.Errorf("password reset email payload is missing email or token")
		}
		return m.Send(ctx, mailer.PasswordResetMessage(p.Email, p.Name, webURL, p.Token))
	}
}

// NewVerifyEmailHandler renders and delivers an email verification message via the configured Mailer.
func NewVerifyEmailHandler(m mailer.Mailer, webURL string) HandlerFunc {
	return func(ctx context.Context, payload []byte) error {
		var p AuthEmailPayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return fmt.Errorf("invalid verify email payload: %w", err)
		}
		if strings.TrimSpace(p.Email) == "" || strings.TrimSpace(p.Token) == "" {
			return fmt.Errorf("verify email payload is missing email or token")
		}
		return m.Send(ctx, mailer.VerifyEmailMessage(p.Email, p.Name, webURL, p.Token))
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

// NewTokenCleanupHandler removes expired refresh tokens, auth tokens, and OAuth auth codes.
func NewTokenCleanupHandler(log *slog.Logger, tokens domain.RefreshTokenRepository, authTokens domain.AuthTokenRepository, oauth domain.OAuthRepository) HandlerFunc {
	return func(ctx context.Context, _ []byte) error {
		now := time.Now().UTC()
		var removedTokens, removedAuthTokens, removedCodes int64
		if tokens != nil {
			n, err := tokens.DeleteExpired(ctx, now)
			if err != nil {
				return err
			}
			removedTokens = n
		}
		if authTokens != nil {
			n, err := authTokens.DeleteExpired(ctx, now)
			if err != nil {
				return err
			}
			removedAuthTokens = n
		}
		if oauth != nil {
			n, err := oauth.DeleteExpiredAuthCodes(ctx, now)
			if err != nil {
				return err
			}
			removedCodes = n
		}
		log.Info("token cleanup finished",
			"removed_refresh_tokens", removedTokens,
			"removed_auth_tokens", removedAuthTokens,
			"removed_auth_codes", removedCodes,
		)
		return nil
	}
}

// NewTeamInviteEmailHandler renders and delivers a team invite email via the configured Mailer.
func NewTeamInviteEmailHandler(m mailer.Mailer, webURL string) HandlerFunc {
	return func(ctx context.Context, payload []byte) error {
		var p TeamInviteEmailPayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return fmt.Errorf("invalid team invite email payload: %w", err)
		}
		if strings.TrimSpace(p.Email) == "" || strings.TrimSpace(p.Token) == "" {
			return fmt.Errorf("team invite email payload is missing email or token")
		}
		return m.Send(ctx, mailer.TeamInviteMessage(p.Email, p.TeamName, p.Role, webURL, p.Token))
	}
}

// NewUploadsCleanupHandler removes pending file uploads older than 24 hours and their storage objects.
func NewUploadsCleanupHandler(log *slog.Logger, files domain.FileRepository, drv storage.Driver) HandlerFunc {
	if log == nil {
		log = slog.Default()
	}
	return func(ctx context.Context, _ []byte) error {
		if files == nil {
			return nil
		}
		cutoff := time.Now().UTC().Add(-24 * time.Hour)
		stale, err := files.ListStalePending(ctx, cutoff, 100)
		if err != nil {
			return err
		}
		removed := 0
		for _, f := range stale {
			if drv != nil {
				_ = drv.Delete(ctx, f.StorageKey)
			}
			if err := files.DeleteByID(ctx, f.ID); err == nil {
				removed++
			}
		}
		if removed > 0 {
			log.Info("cleaned up stale pending uploads", "count", removed)
		}
		return nil
	}
}
