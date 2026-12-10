package sources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestBambooHRFetch(t *testing.T) {
	// ids arrive as strings or numbers; isRemote may be null; locationType "1" means remote.
	srv := fakeAPI(t, "/careers/list", `{"meta":{"totalCount":3},"result":[
		{"id":"41","jobOpeningName":"Somali Interpreter","location":{"city":"Columbus","state":"Ohio"},
		 "atsLocation":{"country":"United States"},"isRemote":null,"locationType":"1"},
		{"id":42,"jobOpeningName":"Office Manager","location":{"city":"Austin","state":"Texas"},"isRemote":false,"locationType":0},
		{"id":null,"jobOpeningName":"Broken row"}]}`)

	got, err := BambooHR{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d jobs, want 2 (a row without an id is skipped)", len(got))
	}
	j := got[0]
	if j.Source != "bamboohr" || j.ExternalID != "acme:41" || j.WorkMode != "remote" ||
		j.Location != "Columbus, Ohio, United States" || j.URL != "https://acme.bamboohr.com/careers/41" {
		t.Fatalf("unexpected job: %+v", j)
	}
	if got[1].ExternalID != "acme:42" || got[1].WorkMode != "unknown" {
		t.Fatalf("unexpected second job: %+v", got[1])
	}
}

func TestBreezyFetch(t *testing.T) {
	srv := fakeAPI(t, "/json", `[
		{"id":"abc123","friendly_id":"arabic-translator","name":"Arabic Translator",
		 "url":"https://acme.breezy.hr/p/abc123-arabic-translator","published_date":"2026-12-01T10:00:00.000Z",
		 "location":{"name":"Remote","is_remote":true,"country":{"name":"Kenya"}}},
		{"id":"def456","friendly_id":"interpreter","name":"Onsite Interpreter",
		 "location":{"city":"Nairobi","country":{"name":"Kenya"},"is_remote":false}}]`)

	got, err := Breezy{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d jobs, want 2", len(got))
	}
	if j := got[0]; j.Source != "breezy" || j.ExternalID != "abc123" || j.WorkMode != "remote" ||
		j.Location != "Remote" || j.PostedAt == nil {
		t.Fatalf("unexpected job: %+v", j)
	}
	// Without a url in the feed, the link is built from the friendly id on the real host.
	if j := got[1]; j.URL != "https://acme.breezy.hr/p/interpreter" || j.Location != "Nairobi, Kenya" || j.WorkMode != "unknown" {
		t.Fatalf("unexpected second job: %+v", j)
	}
}

func TestSubdomainSourcesRejectBadSlugs(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1) }))
	defer srv.Close()

	for name, src := range map[string]Source{
		"bamboohr": BambooHR{Client: testClient(), BaseURL: srv.URL},
		"breezy":   Breezy{Client: testClient(), BaseURL: srv.URL},
	} {
		// The slug becomes part of the hostname: one DNS label, nothing else.
		for _, slug := range []string{"", "acme.evil.com", "acme_co", "-acme", "acme-", "a/b", "user@evil.com", "acme#x"} {
			if _, err := src.Fetch(context.Background(), "X", slug); !errors.Is(err, ErrBadSlug) {
				t.Errorf("%s accepted slug %q (err=%v)", name, slug, err)
			}
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("bad slugs caused %d requests", calls.Load())
	}
}

func TestUnexpectedBodyIsReportedAsSuch(t *testing.T) {
	// An unknown subdomain can answer 200 with a web page; that must be ErrUnexpectedBody.
	srv := fakeAPI(t, "/json", `<!doctype html><html><body>Hire better</body></html>`)
	_, err := Breezy{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "nobody")
	if !errors.Is(err, ErrUnexpectedBody) {
		t.Fatalf("err = %v, want ErrUnexpectedBody", err)
	}
}

func TestFlexString(t *testing.T) {
	cases := map[string]flexString{`"41"`: "41", `41`: "41", `null`: "", `1.5`: "1.5"}
	for in, want := range cases {
		var f flexString
		if err := json.Unmarshal([]byte(in), &f); err != nil || f != want {
			t.Errorf("flexString(%s) = %q, %v; want %q", in, f, err, want)
		}
	}
	var f flexString
	if err := json.Unmarshal([]byte(`{"a":1}`), &f); err == nil {
		t.Error("an object was accepted as an id")
	}
}
