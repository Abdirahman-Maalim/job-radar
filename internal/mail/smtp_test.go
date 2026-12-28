package mail

import (
	"bufio"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"
)

func TestBuildHeaderIncludesExtrasAndMessageID(t *testing.T) {
	h, err := SMTP{From: "no-reply@example.com"}.buildHeader(Message{
		To: "a@example.com", Subject: "Hi",
		Headers: map[string]string{
			"List-Unsubscribe":      "<https://example.com/api/unsubscribe?token=x>",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	}, "text/plain; charset=UTF-8")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"List-Unsubscribe: <https://example.com/api/unsubscribe?token=x>\r\n",
		"List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n", "Message-ID: <", "@example.com>\r\n"} {
		if !strings.Contains(h, want) {
			t.Errorf("header missing %q", want)
		}
	}
}

func TestBuildHeaderRejectsInjection(t *testing.T) {
	bad := []Message{
		{To: "a@example.com\r\nBcc: victim@example.com", Subject: "x"},
		{To: "a@example.com", Subject: "x\nBcc: victim@example.com"},
		{To: "a@example.com", Subject: "x", Headers: map[string]string{"X-Test": "ok\r\nBcc: victim@example.com"}},
		{To: "a@example.com", Subject: "x", Headers: map[string]string{"Bcc": "victim@example.com"}}, // reserved
		{To: "a@example.com", Subject: "x", Headers: map[string]string{"Bad Name": "v"}},             // invalid name
	}
	for i, msg := range bad {
		if _, err := (SMTP{From: "no-reply@example.com"}).compose(msg); err == nil {
			t.Errorf("case %d: expected an error", i)
		}
	}
}

// Parses what compose produced the way a mail client would.
func parse(t *testing.T, raw string) (*mail.Message, map[string]string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	mt, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	if mt != "multipart/alternative" {
		b, _ := io.ReadAll(quotedprintable.NewReader(m.Body))
		parts[mt] = string(b)
		return m, parts
	}
	r := multipart.NewReader(m.Body, params["boundary"])
	for {
		p, err := r.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		pt, _, _ := mime.ParseMediaType(p.Header.Get("Content-Type"))
		b, _ := io.ReadAll(quotedprintable.NewReader(p))
		parts[pt] = string(b)
	}
	return m, parts
}

func TestComposeSendsTextAndHTML(t *testing.T) {
	long := strings.Repeat("Interpreter wanted — Somali ", 60) // one line far over SMTP's 998
	raw, err := SMTP{From: "alerts@example.com", FromName: "LanguageJobs"}.compose(Message{
		To: "a@example.com", Subject: "3 new jobs · Somali → English", Body: long, HTML: "<p>" + long + "</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(raw, "\r\n") {
		if len(line) > 200 { // SMTP's hard limit is 998; quoted-printable keeps body lines under 77
			t.Fatalf("line of %d characters", len(line))
		}
	}
	m, parts := parse(t, raw)
	if parts["text/plain"] != long || parts["text/html"] != "<p>"+long+"</p>" {
		t.Fatalf("parts don't round-trip: %q", parts)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if subject != "3 new jobs · Somali → English" {
		t.Fatalf("subject = %q", subject)
	}
	from, err := mail.ParseAddress(m.Header.Get("From"))
	if err != nil || from.Name != "LanguageJobs" || from.Address != "alerts@example.com" {
		t.Fatalf("from = %v %v", from, err)
	}
}

func TestComposePlainOnly(t *testing.T) {
	raw, err := SMTP{From: "alerts@example.com"}.compose(Message{To: "a@example.com", Subject: "Hi", Body: "Hello, Café\n"})
	if err != nil {
		t.Fatal(err)
	}
	m, parts := parse(t, raw)
	if m.Header.Get("From") != "alerts@example.com" || parts["text/plain"] != "Hello, Café\r\n" {
		t.Fatalf("from %q, parts %q", m.Header.Get("From"), parts)
	}
}

func TestSenderNameCantBreakTheHeader(t *testing.T) {
	for _, name := range []string{`Jobs "Best", Inc`, "Jobs\r\nBcc: x@example.com"} {
		raw, err := SMTP{From: "alerts@example.com", FromName: name}.compose(Message{To: "a@example.com", Subject: "x", Body: "x"})
		if strings.Contains(name, "\n") {
			if err == nil {
				t.Errorf("%q: expected an error", name)
			}
			continue
		}
		m, _ := parse(t, raw)
		if from, err := mail.ParseAddress(m.Header.Get("From")); err != nil || from.Name != name {
			t.Errorf("%q: from = %v %v", name, from, err)
		}
	}
}

func TestErrorsNeverHoldTheRecipient(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = fmt.Fprint(conn, "220 test\r\n")
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "RCPT") {
				_, _ = fmt.Fprint(conn, "550 5.1.1 <Amina@Example.com>: no such user\r\n")
			} else {
				_, _ = fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()
	err = SMTP{Addr: ln.Addr().String(), From: "no-reply@example.com"}.Send(t.Context(),
		Message{To: "amina@example.com", Subject: "Hi", Body: "Hello"})
	if err == nil || strings.Contains(strings.ToLower(err.Error()), "amina") || !strings.Contains(err.Error(), "550") {
		t.Errorf("got %v", err)
	}
}
