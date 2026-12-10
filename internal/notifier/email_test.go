package notifier

import (
	"strings"
	"testing"

	"github.com/Abdirahman-Maalim/job-radar/internal/unsub"
)

func TestDigest(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	userID := "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f"
	tok := unsub.Sign(secret, userID)

	msg := Digest("a@example.com", []Job{
		{ID: "1", Title: "Somali Interpreter", Company: "Acme", Location: "Remote - US", WorkMode: "remote", URL: "https://example.com/1"},
		{ID: "2", Title: "Swahili Translator", Company: "Beta", WorkMode: "unknown", URL: "https://example.com/2"},
	}, "https://jobs.example", tok, "MANAGE-TOKEN")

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
	// The link in the email must verify, for this user only.
	if id, ok := unsub.Verify(secret, tok); !ok || id != userID {
		t.Fatal("unsubscribe token does not verify")
	}
}

func TestDigestSingular(t *testing.T) {
	msg := Digest("a@example.com", []Job{{ID: "1", Title: "T", Company: "C", URL: "https://e.com"}}, "https://x", "t", "m")
	if msg.Subject != "1 new job match" {
		t.Errorf("subject = %q", msg.Subject)
	}
}
