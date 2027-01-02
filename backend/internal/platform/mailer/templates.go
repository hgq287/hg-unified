package mailer

import (
	"fmt"
	"html"
	"net/url"
	"strings"
)

// WelcomeMessage builds a welcome email for a newly registered user.
func WelcomeMessage(to, name, webURL string) Message {
	safeName := strings.TrimSpace(name)
	if safeName == "" {
		safeName = "there"
	}
	base := strings.TrimRight(strings.TrimSpace(webURL), "/")
	if base == "" {
		base = "http://localhost:5173"
	}
	return Message{
		To:       to,
		Subject:  "Welcome to hg-unified",
		TextBody: fmt.Sprintf("Hi %s,\n\nYour account is ready. Open %s to get started.\n", safeName, base),
		HTMLBody: fmt.Sprintf(`<p>Hi %s,</p><p>Your account is ready. Open <a href="%s">%s</a> to get started.</p>`,
			html.EscapeString(safeName), html.EscapeString(base), html.EscapeString(base)),
	}
}

// PasswordResetMessage builds a password reset email containing a single-use token link.
func PasswordResetMessage(to, name, webURL, token string) Message {
	safeName := strings.TrimSpace(name)
	if safeName == "" {
		safeName = "there"
	}
	base := strings.TrimRight(strings.TrimSpace(webURL), "/")
	if base == "" {
		base = "http://localhost:5173"
	}
	link := base + "/reset-password?token=" + url.QueryEscape(token)
	return Message{
		To:      to,
		Subject: "Reset your password",
		TextBody: fmt.Sprintf(
			"Hi %s,\n\nUse the link below to reset your password. It expires in 30 minutes and can be used once.\n\n%s\n\nIf you did not request this, you can ignore this email.\n",
			safeName, link,
		),
		HTMLBody: fmt.Sprintf(
			`<p>Hi %s,</p><p>Click the link below to reset your password. It expires in 30 minutes and can be used once.</p><p><a href="%s">Reset password</a></p><p>If you did not request this, you can ignore this email.</p>`,
			html.EscapeString(safeName), html.EscapeString(link),
		),
	}
}

// VerifyEmailMessage builds an email verification message containing a single-use token link.
func VerifyEmailMessage(to, name, webURL, token string) Message {
	safeName := strings.TrimSpace(name)
	if safeName == "" {
		safeName = "there"
	}
	base := strings.TrimRight(strings.TrimSpace(webURL), "/")
	if base == "" {
		base = "http://localhost:5173"
	}
	link := base + "/verify-email?token=" + url.QueryEscape(token)
	return Message{
		To:      to,
		Subject: "Verify your email address",
		TextBody: fmt.Sprintf(
			"Hi %s,\n\nVerify your email address by opening this link:\n\n%s\n",
			safeName, link,
		),
		HTMLBody: fmt.Sprintf(
			`<p>Hi %s,</p><p>Verify your email address by clicking the link below:</p><p><a href="%s">Verify email</a></p>`,
			html.EscapeString(safeName), html.EscapeString(link),
		),
	}
}

// TeamInviteMessage builds a team invitation email with a single-use accept link.
func TeamInviteMessage(to, teamName, role, webURL, token string) Message {
	base := strings.TrimRight(strings.TrimSpace(webURL), "/")
	if base == "" {
		base = "http://localhost:5173"
	}
	link := base + "/invites/accept?token=" + url.QueryEscape(token)
	return Message{
		To:      to,
		Subject: fmt.Sprintf("You are invited to join %s", teamName),
		TextBody: fmt.Sprintf(
			"You have been invited to join %s as %s.\n\nAccept your invitation here (expires in 7 days):\n\n%s\n",
			teamName, role, link,
		),
		HTMLBody: fmt.Sprintf(
			`<p>You have been invited to join <strong>%s</strong> as <strong>%s</strong>.</p><p><a href="%s">Accept invitation</a> (expires in 7 days)</p>`,
			html.EscapeString(teamName), html.EscapeString(role), html.EscapeString(link),
		),
	}
}
