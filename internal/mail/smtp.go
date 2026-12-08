// Package mail sends plain-text email over SMTP.
package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/smtp"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Message is one plain-text email.
type Message struct {
	To      string
	Subject string
	Body    string
	Headers map[string]string // extra headers, e.g. List-Unsubscribe
}

var (
	headerNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,63}$`)
	// Extra headers may never replace the ones we set ourselves.
	reserved = map[string]bool{
		"from": true, "to": true, "cc": true, "bcc": true, "reply-to": true, "subject": true,
		"date": true, "message-id": true, "mime-version": true,
		"content-type": true, "content-transfer-encoding": true,
	}
)

type SMTP struct {
	Addr       string // host:port, e.g. localhost:1025 (Mailpit) or smtp.example.com:587
	From       string // bare address, e.g. no-reply@example.com
	Username   string
	Password   string
	RequireTLS bool // true outside development: refuse to send unencrypted
}

func (m SMTP) Send(ctx context.Context, msg Message) error {
	header, err := m.buildHeader(msg)
	if err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(m.Addr)
	if err != nil {
		return fmt.Errorf("mail: invalid SMTP address: %w", err)
	}

	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", m.Addr)
	if err != nil {
		return fmt.Errorf("mail: dial: %w", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)

	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mail: handshake: %w", err)
	}
	defer c.Close()

	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("mail: starttls: %w", err)
		}
	} else if m.RequireTLS {
		return errors.New("mail: server does not offer STARTTLS")
	}
	if m.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", m.Username, m.Password, host)); err != nil {
			return fmt.Errorf("mail: auth: %w", err)
		}
	}
	if err := c.Mail(m.From); err != nil {
		return fmt.Errorf("mail: from: %w", err)
	}
	if err := c.Rcpt(msg.To); err != nil {
		return fmt.Errorf("mail: rcpt: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: data: %w", err)
	}
	if _, err := io.WriteString(w, header+"\r\n"+msg.Body); err != nil {
		return fmt.Errorf("mail: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: send: %w", err)
	}
	return c.Quit()
}

// buildHeader assembles the header block and refuses anything that could inject headers.
func (m SMTP) buildHeader(msg Message) (string, error) {
	if strings.ContainsAny(msg.To+msg.Subject+m.From, "\r\n") {
		return "", errors.New("mail: header contains a line break")
	}
	var b strings.Builder
	write := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	write("From", m.From)
	write("To", msg.To)
	write("Subject", msg.Subject)
	write("Date", time.Now().Format(time.RFC1123Z))
	write("Message-ID", messageID(m.From))
	write("MIME-Version", "1.0")
	write("Content-Type", "text/plain; charset=UTF-8")
	write("Content-Transfer-Encoding", "8bit")

	keys := make([]string, 0, len(msg.Headers))
	for k := range msg.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys) // stable order, so tests and diffs are predictable
	for _, k := range keys {
		v := msg.Headers[k]
		if !headerNameRe.MatchString(k) || reserved[strings.ToLower(k)] || strings.ContainsAny(v, "\r\n") {
			return "", fmt.Errorf("mail: invalid extra header %q", k)
		}
		write(k, v)
	}
	return b.String(), nil
}

// messageID returns a unique Message-ID; mail providers trust messages that have one.
func messageID(from string) string {
	domain := "localhost"
	if at := strings.LastIndex(from, "@"); at >= 0 {
		domain = from[at+1:]
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "<" + hex.EncodeToString(b) + "@" + domain + ">"
}
