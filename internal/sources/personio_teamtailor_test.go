package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPersonioFetch(t *testing.T) {
	srv := fakeAPI(t, "/xml", `<?xml version="1.0" encoding="UTF-8"?>
<workzag-jobs>
  <position>
    <id>2894524</id>
    <subcompany>Acme GmbH</subcompany>
    <office>Berlin</office>
    <additionalOffices><office>Remote</office><office>Hamburg</office></additionalOffices>
    <department>Localization</department>
    <name>German-Somali Translator (freelance)</name>
    <jobDescriptions>
      <jobDescription><name>Your tasks</name><value><![CDATA[<p>Translate &amp; review</p>]]></value></jobDescription>
    </jobDescriptions>
    <employmentType>freelance</employmentType>
    <createdAt>2026-11-18T13:11:30+00:00</createdAt>
  </position>
  <position><id> </id><name>Broken row</name></position>
</workzag-jobs>`)

	got, err := Personio{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d jobs, want 1 (a position without an id is skipped)", len(got))
	}
	j := got[0]
	if j.Source != "personio" || j.ExternalID != "2894524" || j.WorkMode != "remote" ||
		j.Location != "Berlin, Remote, Hamburg" || j.PostedAt == nil ||
		j.URL != "https://acme.jobs.personio.de/job/2894524?language=en" ||
		!strings.Contains(j.Description, "Translate & review") {
		t.Fatalf("unexpected job: %+v", j)
	}
}

func TestTeamtailorFetch(t *testing.T) {
	srv := fakeAPI(t, "/jobs.rss", `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:tt="https://teamtailor.com/locations">
  <channel>
    <title>Acme jobs</title>
    <item>
      <title>Arabic Interpreter</title>
      <link>https://careers.acme.com/jobs/123-arabic-interpreter</link>
      <guid>https://careers.acme.com/jobs/123-arabic-interpreter</guid>
      <pubDate>Tue, 01 Dec 2026 10:00:00 +0100</pubDate>
      <description><![CDATA[<p>Medical &amp; legal calls</p>]]></description>
      <remoteStatus>hybrid</remoteStatus>
      <tt:locations>
        <tt:location><tt:name>Stockholm</tt:name><tt:city>Stockholm</tt:city><tt:country>Sweden</tt:country></tt:location>
        <tt:location><tt:city>Malmö</tt:city><tt:country>Sweden</tt:country></tt:location>
      </tt:locations>
    </item>
    <item>
      <title>Remote Somali Translator</title>
      <link>https://careers.acme.com/jobs/124-somali</link>
      <remoteStatus>fully</remoteStatus>
    </item>
  </channel>
</rss>`)

	got, err := Teamtailor{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d jobs, want 2", len(got))
	}
	j := got[0]
	if j.Source != "teamtailor" || j.WorkMode != "hybrid" || j.Location != "Stockholm; Malmö, Sweden" ||
		j.PostedAt == nil || j.Description != "Medical & legal calls" ||
		j.ExternalID != "https://careers.acme.com/jobs/123-arabic-interpreter" {
		t.Fatalf("unexpected job: %+v", j)
	}
	// Without a guid, the link is the id.
	if got[1].ExternalID != "https://careers.acme.com/jobs/124-somali" || got[1].WorkMode != "remote" {
		t.Fatalf("unexpected second job: %+v", got[1])
	}
}

func TestTeamtailorModes(t *testing.T) {
	for in, want := range map[string]string{"fully": "remote", "hybrid": "hybrid", "none": "onsite",
		"temporary": "unknown", "": "unknown", " Fully ": "remote"} {
		if got := teamtailorMode(in); got != want {
			t.Errorf("teamtailorMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestXMLSourcesNeverReadAWebPageAsAnEmptyFeed(t *testing.T) {
	// An unknown subdomain can answer 200 with HTML. Decoding it as "no jobs" would close
	// every job the company has, so it must be an error instead.
	page := `<!DOCTYPE html><html><head><title>Hire better</title></head><body></body></html>`
	for name, fetch := range map[string]func(base string) error{
		"personio": func(base string) error {
			_, err := Personio{Client: testClient(), BaseURL: base}.Fetch(context.Background(), "X", "nobody")
			return err
		},
		"teamtailor": func(base string) error {
			_, err := Teamtailor{Client: testClient(), BaseURL: base}.Fetch(context.Background(), "X", "nobody")
			return err
		},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(page)) }))
		if err := fetch(srv.URL); !errors.Is(err, ErrUnexpectedBody) {
			t.Errorf("%s: err = %v, want ErrUnexpectedBody", name, err)
		}
		srv.Close()
	}
}

func TestXMLExternalEntitiesAreNeverRead(t *testing.T) {
	// XXE: a hostile feed declares an entity pointing at a local file. Go's decoder never
	// resolves it, so decoding fails and nothing from the file can appear in a job.
	srv := fakeAPI(t, "/xml", `<?xml version="1.0"?>
<!DOCTYPE workzag-jobs [<!ENTITY secret SYSTEM "file:///etc/passwd">]>
<workzag-jobs><position><id>1</id><name>&secret;</name></position></workzag-jobs>`)
	got, err := Personio{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "X", "acme")
	if err == nil {
		for _, j := range got {
			if strings.Contains(j.Title, "root:") {
				t.Fatal("an external entity was resolved")
			}
		}
		t.Fatal("expected the undefined entity to be rejected")
	}
}

func TestXMLSourcesRejectBadSlugs(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1) }))
	defer srv.Close()
	for name, src := range map[string]Source{
		"personio":   Personio{Client: testClient(), BaseURL: srv.URL},
		"teamtailor": Teamtailor{Client: testClient(), BaseURL: srv.URL},
	} {
		for _, slug := range []string{"", "acme.evil.com", "acme_co", "-acme", "a/b", "user@evil.com"} {
			if _, err := src.Fetch(context.Background(), "X", slug); !errors.Is(err, ErrBadSlug) {
				t.Errorf("%s accepted slug %q (err=%v)", name, slug, err)
			}
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("bad slugs caused %d requests", calls.Load())
	}
}
