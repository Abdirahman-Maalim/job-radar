package signup

import (
	"strings"
	"testing"
)

func TestConfirmationBodyListsWhatTheLinkTurnsOn(t *testing.T) {
	in := Request{
		Name:          "<a href=evil>click</a>", // free text: must never reach the email
		LanguagePairs: []LanguagePair{{Source: "en", Target: "so"}, {Source: "en", Target: "ar"}},
		ServiceTypes:  []string{"interpreting", "ai_training"},
	}
	body := ConfirmationBody(in, "https://example.com/confirm#token=abc")
	for _, want := range []string{
		"https://example.com/confirm#token=abc",
		"Language pairs: EN -> SO, EN -> AR",
		"Work: interpreting, ai training",
		"If these are not what you chose",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body is missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "evil") || strings.Contains(body, "click") {
		t.Fatalf("the name reached the email:\n%s", body)
	}
}
