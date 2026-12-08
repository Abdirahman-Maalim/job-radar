package mail

import (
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
	})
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
		if _, err := (SMTP{From: "no-reply@example.com"}).buildHeader(msg); err == nil {
			t.Errorf("case %d: expected an error", i)
		}
	}
}
