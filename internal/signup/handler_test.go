package signup

import (
	"net/http"
	"net/http/httptest"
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
		"Language pairs: English → Somali, English → Arabic",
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

func TestSignupAllowsTwoPairsOnTheFreePlan(t *testing.T) {
	h := &Handler{} // the limit is checked before anything is stored
	body := `{"name":"T","email":"t@example.com","service_types":["interpreting"],
		"language_pairs":[{"source":"en","target":"so"},{"source":"en","target":"ar"},{"source":"en","target":"sw"}],
		"work_types":["freelance"],"work_modes":["remote"],"country":"KE","consent":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/signup", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Signup(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "free plan includes up to 2") {
		t.Fatalf("3 pairs on sign-up: %d %s", rec.Code, rec.Body)
	}
}
