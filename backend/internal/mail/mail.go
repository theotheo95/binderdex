// Package mail sends the app's emails (sign-in codes).
package mail

import (
	"context"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Sender delivers a plain-text email.
type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// SMTP sends through an SMTP server. smtp.SendMail upgrades to TLS with
// STARTTLS whenever the server offers it (port 587 at most providers), and
// only sends credentials over TLS or to localhost.
type SMTP struct {
	Addr     string // host:port
	Username string // optional; no auth when empty
	Password string
	From     string // e.g. "BinderDex <no-reply@example.com>"
}

func (s SMTP) Send(ctx context.Context, to, subject, body string) error {
	if strings.ContainsAny(to+subject, "\r\n") {
		return fmt.Errorf("mail: header contains a line break")
	}
	msg := strings.Join([]string{
		"From: " + s.From,
		"To: " + to,
		"Subject: " + mime.QEncoding.Encode("utf-8", subject),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"",
		strings.ReplaceAll(body, "\n", "\r\n"),
	}, "\r\n")

	var auth smtp.Auth
	if s.Username != "" {
		host, _, _ := net.SplitHostPort(s.Addr)
		auth = smtp.PlainAuth("", s.Username, s.Password, host)
	}
	// net/smtp takes no context; run it aside so a hung server can't hold
	// the request past its deadline.
	done := make(chan error, 1)
	go func() { done <- smtp.SendMail(s.Addr, auth, envelope(s.From), []string{to}, []byte(msg)) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// envelope extracts the bare address from "Name <addr>".
func envelope(from string) string {
	if i, j := strings.LastIndex(from, "<"), strings.LastIndex(from, ">"); i >= 0 && j > i {
		return from[i+1 : j]
	}
	return from
}

// Log writes emails to the log instead of sending them, for running
// locally without a mail server.
type Log struct{ Logger *slog.Logger }

func (l Log) Send(_ context.Context, to, subject, body string) error {
	l.Logger.Warn("email not sent (SMTP_HOST unset); logged instead", "to", to, "subject", subject, "body", body)
	return nil
}
