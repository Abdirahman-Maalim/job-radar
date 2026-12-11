package emails

import (
	"strings"
	"testing"
)

var site = Site{Name: "TranslationJobs", BaseURL: "https://jobs.example"}

func TestDigestEscapesWhatComesFromTheInternet(t *testing.T) {
	html, err := Digest(DigestData{Site: site, Heading: "2 new jobs", Jobs: []DigestJob{
		{Title: `<script>alert(1)</script>Interpreter`, Company: `Evil "Co" <img src=x onerror=alert(1)>`,
			Meta: "Remote", URL: "javascript:alert(1)"},
		{Title: "Somali Interpreter", Company: "LanguageLine", URL: "https://example.com/jobs/1?a=1&b=2"},
	}, Footer: Footer{ManageURL: "https://jobs.example/manage#token=abc", UnsubURL: "https://jobs.example/unsubscribe#token=def"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script>", "<img", "javascript:"} {
		if strings.Contains(html, bad) {
			t.Errorf("%q reached the email", bad)
		}
	}
	for _, want := range []string{"&lt;script&gt;", "&lt;img src=x", `href="https://example.com/jobs/1?a=1&amp;b=2"`,
		`href="https://jobs.example/manage#token=abc"`, "Unsubscribe", "Somali Interpreter"} {
		if !strings.Contains(html, want) {
			t.Errorf("%q missing", want)
		}
	}
	// The unsafe job keeps its text but gets no link.
	if strings.Count(html, `<a href="https://example.com`) != 1 {
		t.Error("only the https job may be a link")
	}
}

func TestEveryEmailRenders(t *testing.T) {
	cases := map[string]func() (string, error){
		"confirm": func() (string, error) {
			return Confirm(ConfirmData{Site: site, Link: "https://jobs.example/confirm#token=x", Pairs: []string{"English → Somali"}, Services: []string{"interpreting"}})
		},
		"manage-link": func() (string, error) {
			return ManageLink(LinkData{Site: site, Link: "https://jobs.example/manage#token=x"})
		},
		"reminder": func() (string, error) {
			return Reminder(ReminderData{Site: site, Until: "14 December 2026", FreePairs: 2, MPesa: true, Link: "https://jobs.example/manage#token=x"})
		},
	}
	for name, fn := range cases {
		html, err := fn()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(html, `href="https://jobs.example/`) || !strings.Contains(html, "TranslationJobs") {
			t.Errorf("%s: button link or site name missing", name)
		}
	}
	html, _ := Reminder(ReminderData{Site: site, Until: "x", FreePairs: 2, MPesa: false, Link: "https://jobs.example/manage"})
	if strings.Contains(html, "M-Pesa") {
		t.Error("reminder offers M-Pesa to someone outside Kenya")
	}
}
