// Package mailer sends plain-text email over SMTP (SMTP_HOST, SMTP_PORT,
// SMTP_USERNAME, SMTP_PASSWORD, SMTP_FROM). Without SMTP_HOST it is disabled;
// in development it logs the letter instead so flows can be tested locally.
package mailer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"time"
)

var ErrDisabled = errors.New("email is not configured")

type Mailer struct {
	host, port, user, pass, from string
	devLog                       *slog.Logger
}

func FromEnv(logger *slog.Logger) *Mailer {
	m := &Mailer{host: os.Getenv("SMTP_HOST"), port: os.Getenv("SMTP_PORT"), user: os.Getenv("SMTP_USERNAME"), pass: os.Getenv("SMTP_PASSWORD"), from: os.Getenv("SMTP_FROM")}
	if m.port == "" {
		m.port = "587"
	}
	if m.host == "" && os.Getenv("APP_ENV") == "development" {
		m.devLog = logger
	}
	return m
}

func (m *Mailer) Enabled() bool { return m != nil && (m.host != "" || m.devLog != nil) }

// ValidAddress accepts a single bare address without display name.
func ValidAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && len(s) <= 254 && !strings.ContainsAny(s, "\r\n")
}

func (m *Mailer) Send(ctx context.Context, to, subject, body string) error {
	if !m.Enabled() {
		return ErrDisabled
	}
	if !ValidAddress(to) {
		return errors.New("invalid recipient")
	}
	if m.host == "" {
		m.devLog.Info("development email (SMTP not configured)", "to", to, "subject", subject, "body", body)
		return nil
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\nDate: %s\r\n\r\n%s",
		m.from, to, mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z), strings.ReplaceAll(body, "\n", "\r\n"))
	var auth smtp.Auth
	if m.user != "" {
		auth = smtp.PlainAuth("", m.user, m.pass, m.host)
	}
	done := make(chan error, 1)
	go func() {
		done <- smtp.SendMail(net.JoinHostPort(m.host, m.port), auth, m.from, []string{to}, []byte(msg))
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
