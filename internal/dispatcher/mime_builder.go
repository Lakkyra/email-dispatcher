package dispatcher

import (
	"bytes"
	"fmt"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"
)

// EmailMessage contains the core data needed to build an RFC 2046 email.
type EmailMessage struct {
	From     string
	To       string
	Subject  string
	TextBody string
	HTMLBody string
}

// BuildMIMEMultipart generates a compliant RFC 2046 multipart/alternative email message.
func BuildMIMEMultipart(msg EmailMessage) ([]byte, error) {
	if strings.TrimSpace(msg.To) == "" {
		return nil, fmt.Errorf("recipient 'To' address cannot be empty")
	}
	if strings.TrimSpace(msg.From) == "" {
		return nil, fmt.Errorf("sender 'From' address cannot be empty")
	}

	// Sanitize addresses
	toAddr, err := mail.ParseAddress(msg.To)
	if err != nil {
		return nil, fmt.Errorf("invalid 'To' address %q: %w", msg.To, err)
	}
	fromAddr, err := mail.ParseAddress(msg.From)
	if err != nil {
		return nil, fmt.Errorf("invalid 'From' address %q: %w", msg.From, err)
	}

	boundary := fmt.Sprintf("=_boundary_%d_%s", time.Now().UnixNano(), "email_dispatcher")

	var buf bytes.Buffer

	// Top-level MIME Headers
	buf.WriteString(fmt.Sprintf("From: %s\r\n", fromAddr.String()))
	buf.WriteString(fmt.Sprintf("To: %s\r\n", toAddr.String()))
	buf.WriteString(fmt.Sprintf("Subject: %s\r\n", strings.TrimSpace(msg.Subject)))
	buf.WriteString("MIME-Version: 1.0\r\n")
	buf.WriteString(fmt.Sprintf("Content-Type: multipart/alternative; boundary=\"%s\"\r\n", boundary))
	buf.WriteString("\r\n")

	// 1. Plain Text Alternative Part
	buf.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	buf.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n")
	buf.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
	buf.WriteString("\r\n")

	var textBuf bytes.Buffer
	qpWriter := quotedprintable.NewWriter(&textBuf)
	if _, err := qpWriter.Write([]byte(msg.TextBody)); err != nil {
		return nil, fmt.Errorf("failed encoding text body: %w", err)
	}
	if err := qpWriter.Close(); err != nil {
		return nil, fmt.Errorf("failed closing text quoted-printable writer: %w", err)
	}
	buf.Write(textBuf.Bytes())
	buf.WriteString("\r\n")

	// 2. HTML Alternative Part (if provided)
	if strings.TrimSpace(msg.HTMLBody) != "" {
		buf.WriteString(fmt.Sprintf("--%s\r\n", boundary))
		buf.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n")
		buf.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
		buf.WriteString("\r\n")

		var htmlBuf bytes.Buffer
		htmlQP := quotedprintable.NewWriter(&htmlBuf)
		if _, err := htmlQP.Write([]byte(msg.HTMLBody)); err != nil {
			return nil, fmt.Errorf("failed encoding html body: %w", err)
		}
		if err := htmlQP.Close(); err != nil {
			return nil, fmt.Errorf("failed closing html quoted-printable writer: %w", err)
		}
		buf.Write(htmlBuf.Bytes())
		buf.WriteString("\r\n")
	}

	// Close Boundary
	buf.WriteString(fmt.Sprintf("--%s--\r\n", boundary))

	return buf.Bytes(), nil
}
