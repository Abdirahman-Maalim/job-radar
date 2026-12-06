package jobs

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

func valid() Job {
	return Job{Source: "greenhouse", ExternalID: "1", CompanyName: "Acme",
		URL: "https://example.com/jobs/1", Title: "Somali Interpreter"}
}

func TestCleanRejectsUnsafeURLs(t *testing.T) {
	for _, u := range []string{"javascript:alert(1)", "data:text/html,hi", "ftp://x/y", "", "//no-scheme"} {
		j := valid()
		j.URL = u
		if _, err := j.Clean(); err == nil {
			t.Fatalf("URL %q should be rejected", u)
		}
	}
}

func TestCleanNormalizesAndBounds(t *testing.T) {
	j := valid()
	j.Title = "  Somali\x00   Interpreter  "
	j.URL = "HTTPS://example.com/jobs/1"
	j.Description = strings.Repeat("é", maxDescription+10)
	got, err := j.Clean()
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Somali Interpreter" {
		t.Fatalf("title: %q", got.Title)
	}
	if !strings.HasPrefix(got.URL, "https://") {
		t.Fatalf("url scheme not normalized: %q", got.URL)
	}
	if n := utf8.RuneCountInString(got.Description); n != maxDescription {
		t.Fatalf("description length %d, want %d", n, maxDescription)
	}
	if got.WorkMode != "unknown" {
		t.Fatalf("work mode: %q", got.WorkMode)
	}
}

func TestFingerprintIgnoresCaseAndSpacing(t *testing.T) {
	a := Job{CompanyName: "Acme", Title: "Somali Interpreter", Location: "Remote"}
	b := Job{CompanyName: "ACME", Title: "somali   interpreter", Location: " remote "}
	c := Job{CompanyName: "Acme", Title: "Swahili Interpreter", Location: "Remote"}
	if !bytes.Equal(a.Fingerprint(), b.Fingerprint()) {
		t.Fatal("same job should have the same fingerprint")
	}
	if bytes.Equal(a.Fingerprint(), c.Fingerprint()) {
		t.Fatal("different jobs must have different fingerprints")
	}
}

func TestHTMLToText(t *testing.T) {
	in := `<p>Hello&nbsp;<b>wor</b>ld</p><script>alert(1)</script><style>p{}</style><ul><li>One</li><li>Two</li></ul>`
	if got := HTMLToText(in); got != "Hello world One Two" {
		t.Fatalf("got %q", got)
	}
}
