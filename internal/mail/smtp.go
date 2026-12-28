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
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"net/textproto"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Message is one plain-text email.
type Message struct {
	To      string
	Subject string
	Body    string            // plain text; always sent, for clients that don't show HTML
	HTML    string            // optional HTML version of the same email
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
	FromName   string // shown as the sender, e.g. LanguageJobs; may be empty
	Username   string
	Password   string
	RequireTLS bool // true outside development: refuse to send unencrypted
}

// Send delivers one email. Mail servers often repeat the address in their answer, and
// errors end up in logs, so it is taken out.
func (m SMTP) Send(ctx context.Context, msg Message) error {
	err := m.send(ctx, msg)
	if err != nil && msg.To != "" && strings.Contains(strings.ToLower(err.Error()), strings.ToLower(msg.To)) {
		return errors.New(regexp.MustCompile("(?i)"+regexp.QuoteMeta(msg.To)).ReplaceAllString(err.Error(), "(recipient)"))
	}
	return err
}

func (m SMTP) send(ctx context.Context, msg Message) error {
	data, err := m.compose(msg)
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
	if _, err := io.WriteString(w, data); err != nil {
		return fmt.Errorf("mail: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: send: %w", err)
	}
	return c.Quit()
}

// buildHeader assembles the header block and refuses anything that could inject headers.
// compose builds the whole message: headers, then the body. Bodies are quoted-printable,
// so no line is ever too long for SMTP and any UTF-8 text survives every server.
func (m SMTP) compose(msg Message) (string, error) {
	var body strings.Builder
	var ctype string
	if msg.HTML == "" {
		ctype = "text/plain; charset=UTF-8"
		if err := writeQP(&body, msg.Body); err != nil {
			return "", err
		}
	} else {
		mw := multipart.NewWriter(&body)
		ctype = "multipart/alternative; boundary=" + mw.Boundary()
		// Plain first, HTML last: clients show the last version they can display.
		for _, part := range []struct{ ctype, text string }{
			{"text/plain; charset=UTF-8", msg.Body},
			{"text/html; charset=UTF-8", msg.HTML},
		} {
			pw, err := mw.CreatePart(textproto.MIMEHeader{
				"Content-Type":              {part.ctype},
				"Content-Transfer-Encoding": {"quoted-printable"},
			})
			if err != nil {
				return "", err
			}
			if err := writeQP(pw, part.text); err != nil {
				return "", err
			}
		}
		if err := mw.Close(); err != nil {
			return "", err
		}
	}
	header, err := m.buildHeader(msg, ctype)
	if err != nil {
		return "", err
	}
	return header + "\r\n" + body.String(), nil
}

func writeQP(w io.Writer, text string) error {
	qp := quotedprintable.NewWriter(w)
	if _, err := io.WriteString(qp, text); err != nil {
		return err
	}
	return qp.Close()
}

func (m SMTP) buildHeader(msg Message, contentType string) (string, error) {
	if strings.ContainsAny(msg.To+msg.Subject+m.From+m.FromName, "\r\n") {
		return "", errors.New("mail: header contains a line break")
	}
	var b strings.Builder
	write := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	from := m.From
	if m.FromName != "" {
		// Encoded word: quotes, commas or non-ASCII in the name can't break the header.
		from = mime.QEncoding.Encode("UTF-8", m.FromName) + " <" + m.From + ">"
		if mime.QEncoding.Encode("UTF-8", m.FromName) == m.FromName {
			from = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(m.FromName) + `" <` + m.From + ">"
		}
	}
	write("From", from)
	write("To", msg.To)
	write("Subject", mime.QEncoding.Encode("UTF-8", msg.Subject))
	write("Date", time.Now().Format(time.RFC1123Z))
	write("Message-ID", messageID(m.From))
	write("MIME-Version", "1.0")
	write("Content-Type", contentType)
	if !strings.HasPrefix(contentType, "multipart/") {
		write("Content-Transfer-Encoding", "quoted-printable")
	}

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

func messageID(from string) string {
	domain := "localhost"
	if at := strings.LastIndex(from, "@"); at >= 0 {
		domain = from[at+1:]
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "<" + hex.EncodeToString(b) + "@" + domain + ">"
}
