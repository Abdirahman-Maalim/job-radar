package notifier

import (
	"strings"
	"testing"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/emails"
	"github.com/Abdirahman-Maalim/job-radar/internal/unsub"
)

func TestDigest(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	userID := "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f"
	tok := unsub.Sign(secret, userID)

	msg := Digest(emails.Site{Name: "TJ", BaseURL: "https://jobs.example"}, "a@example.com", []Job{
		{ID: "1", Title: "Somali Interpreter", Company: "Acme", Location: "Remote - US", WorkMode: "remote", URL: "https://example.com/1"},
		{ID: "2", Title: "Swahili Translator", Company: "Beta", WorkMode: "unknown", URL: "https://example.com/2", Source: "adzuna"},
	}, tok, "MANAGE-TOKEN")

	if msg.Subject != "2 new job matches" {
		t.Errorf("subject = %q", msg.Subject)
	}
	for _, want := range []string{
		"1. Somali Interpreter", "Acme | Remote - US | remote", "https://example.com/2",
		"We never ask you for money", "https://jobs.example/unsubscribe#token=" + tok,
		"delete your data: https://jobs.example/manage#token=MANAGE-TOKEN",
	} {
		if !strings.Contains(msg.Body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if strings.Contains(msg.Body, "unknown") {
		t.Error("an unknown work mode should not be shown")
	}
	if h := msg.Headers["List-Unsubscribe"]; !strings.HasPrefix(h, "<https://jobs.example/api/unsubscribe?token=") {
		t.Errorf("List-Unsubscribe = %q", h)
	}
	if msg.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
		t.Error("missing one-click header")
	}
	if !strings.Contains(msg.Body, "via Adzuna (https://www.adzuna.co.uk)") || strings.Count(msg.Body, "via ") != 1 {
		t.Error("the Adzuna job must be credited, and only that one")
	}
	for _, want := range []string{"Somali Interpreter", `href="https://example.com/1"`, "Remote - US · remote",
		`href="https://www.adzuna.co.uk"`,
		`href="https://jobs.example/manage#token=MANAGE-TOKEN"`} {
		if !strings.Contains(msg.HTML, want) {
			t.Errorf("html missing %q", want)
		}
	}
	// The link in the email must verify, for this user only.
	if id, ok := unsub.Verify(secret, tok); !ok || id != userID {
		t.Fatal("unsubscribe token does not verify")
	}
}

// Jooble's terms: its link stays exactly as sent, and the credit goes to that country's site.
func TestJoobleCredit(t *testing.T) {
	link := "https://ke.jooble.org/desc/-123?ckey=somali+interpreter&rgn=-1&pos=1&elckey=99"
	msg := Digest(emails.Site{Name: "TJ", BaseURL: "https://jobs.example"}, "a@example.com", []Job{
		{ID: "1", Title: "Somali Interpreter", Company: "Acme", URL: link, Source: "jooble"},
	}, "T", "M")
	if !strings.Contains(msg.Body, "\n   "+link+"\n") || !strings.Contains(msg.Body, "via Jooble (https://ke.jooble.org)") {
		t.Errorf("body:\n%s", msg.Body)
	}
	if !strings.Contains(msg.HTML, `href="https://ke.jooble.org"`) {
		t.Error("html: Jooble credit missing")
	}
	for url, want := range map[string]string{
		"https://jooble.org/desc/1":         "https://jooble.org",
		"https://jooble.org.evil.example/1": "https://jooble.org",
		"https://eviljooble.org/desc/1":     "https://jooble.org",
	} {
		if _, got := boardCredit("jooble", url); got != want {
			t.Errorf("%s: credit %s, want %s", url, got, want)
		}
	}
}

func TestDigestSingular(t *testing.T) {
	msg := Digest(emails.Site{Name: "TJ", BaseURL: "https://x"}, "a@example.com", []Job{{ID: "1", Title: "T", Company: "C", URL: "https://e.com"}}, "t", "m")
	if msg.Subject != "1 new job match" {
		t.Errorf("subject = %q", msg.Subject)
	}
}

func TestPostedAgo(t *testing.T) {
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { t := now.Add(d); return &t }
	for _, tc := range []struct {
		posted *time.Time
		want   string
	}{
		{nil, ""},
		{at(-2 * time.Hour), "posted today"},
		{at(-20 * time.Hour), "posted yesterday"}, // 13:00 the day before
		{at(-3 * 24 * time.Hour), "posted 3 days ago"},
		{at(-30 * 24 * time.Hour), "posted 30 days ago"},
		{at(-31 * 24 * time.Hour), ""}, // older: say nothing
		{at(48 * time.Hour), ""},       // a date in the future is wrong: say nothing
	} {
		if got := postedAgo(tc.posted, now); got != tc.want {
			t.Errorf("postedAgo(%v) = %q, want %q", tc.posted, got, tc.want)
		}
	}
}
