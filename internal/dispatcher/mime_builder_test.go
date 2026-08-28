package dispatcher

import (
	"strings"
	"testing"
)

func TestBuildMIMEMultipart(t *testing.T) {
	msg := EmailMessage{
		From:     "Campaign Team <noreply@example.com>",
		To:       "John Doe <john.doe@example.com>",
		Subject:  "Welcome to the Platform!",
		TextBody: "Hello John,\nWelcome to our platform.\nThanks,\nTeam",
		HTMLBody: "<h2>Hello John,</h2><p>Welcome to our platform.</p><p>Thanks,<br>Team</p>",
	}

	rawMIME, err := BuildMIMEMultipart(msg)
	if err != nil {
		t.Fatalf("failed building MIME: %v", err)
	}

	content := string(rawMIME)

	// Check top-level headers
	if !strings.Contains(content, "noreply@example.com") || !strings.Contains(content, "From:") {
		t.Errorf("missing From header in MIME message")
	}
	if !strings.Contains(content, "john.doe@example.com") || !strings.Contains(content, "To:") {
		t.Errorf("missing To header in MIME message")
	}
	if !strings.Contains(content, "Subject: Welcome to the Platform!") {
		t.Errorf("missing Subject header in MIME message")
	}
	if !strings.Contains(content, "MIME-Version: 1.0") {
		t.Errorf("missing MIME-Version header")
	}
	if !strings.Contains(content, "Content-Type: multipart/alternative;") {
		t.Errorf("missing multipart/alternative Content-Type")
	}

	// Check sub-parts
	if !strings.Contains(content, "Content-Type: text/plain; charset=\"UTF-8\"") {
		t.Errorf("missing plain text part")
	}
	if !strings.Contains(content, "Content-Type: text/html; charset=\"UTF-8\"") {
		t.Errorf("missing html part")
	}
	if !strings.Contains(content, "Hello John") {
		t.Errorf("missing body text in MIME output")
	}
}

func TestBuildMIMEMultipart_InvalidAddresses(t *testing.T) {
	_, err := BuildMIMEMultipart(EmailMessage{
		From: "invalid-email",
		To:   "valid@example.com",
	})
	if err == nil {
		t.Errorf("expected error with invalid sender email, got nil")
	}

	_, err = BuildMIMEMultipart(EmailMessage{
		From: "valid@example.com",
		To:   "",
	})
	if err == nil {
		t.Errorf("expected error with empty recipient, got nil")
	}
}
