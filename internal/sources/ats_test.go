package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

// fakeAPI serves body at exactly path; anything else is a 404.
func fakeAPI(t *testing.T, path, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAshbyFetch(t *testing.T) {
	srv := fakeAPI(t, "/posting-api/job-board/acme", `{"jobs":[
		{"id":"a1","title":"Spanish Language Expert","location":"Remote","isListed":true,
		 "secondaryLocations":[{"location":"Mexico"},{"location":"remote"}],
		 "workplaceType":"Remote","jobUrl":"https://jobs.ashbyhq.com/acme/a1",
		 "publishedAt":"2026-12-01T10:00:00.123+00:00","descriptionPlain":"Review Spanish text."},
		{"id":"a2","title":"Hidden Job","isListed":false,"jobUrl":"https://jobs.ashbyhq.com/acme/a2"}]}`)

	got, err := Ashby{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d jobs, want 1 (unlisted jobs must be skipped)", len(got))
	}
	j := got[0]
	if j.Source != "ashby" || j.ExternalID != "a1" || j.WorkMode != "remote" || j.Location != "Remote, Mexico" ||
		j.Description != "Review Spanish text." || j.PostedAt == nil {
		t.Fatalf("unexpected job: %+v", j)
	}
}

func TestWorkableFetch(t *testing.T) {
	srv := fakeAPI(t, "/api/v1/widget/accounts/acme", `{"name":"Acme","jobs":[
		{"shortcode":"ABC123","title":"Somali Interpreter","url":"https://apply.workable.com/j/ABC123",
		 "telecommuting":true,"published_on":"2026-12-01","city":"Nairobi","state":"","country":"Kenya",
		 "description":"<p>Phone &amp; video calls</p>"},
		{"shortcode":"DEF456","title":"Office Manager","shortlink":"https://apply.workable.com/j/DEF456",
		 "telecommuting":false}]}`)

	got, err := Workable{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d jobs, want 2", len(got))
	}
	j := got[0]
	if j.ExternalID != "ABC123" || j.WorkMode != "remote" || j.Location != "Nairobi, Kenya" ||
		j.Description != "Phone & video calls" || j.PostedAt == nil {
		t.Fatalf("unexpected job: %+v", j)
	}
	// telecommuting=false is not proof of on-site, and the shortlink is the fallback URL.
	if got[1].WorkMode != "unknown" || got[1].URL != "https://apply.workable.com/j/DEF456" {
		t.Fatalf("unexpected second job: %+v", got[1])
	}
}

func TestRecruiteeFetch(t *testing.T) {
	srv := fakeAPI(t, "/api/offers/", `{"offers":[
		{"id":77,"title":"Arabic Translator","status":"published","careers_url":"https://acme.recruitee.com/o/arabic",
		 "location":"","city":"Amsterdam","country":"Netherlands","remote":true,"hybrid":true,
		 "published_at":"2026-07-27 14:23:51 UTC","description":"<p>Translate</p>","requirements":"<ul><li>Native Arabic</li></ul>"},
		{"id":78,"title":"Old Job","status":"closed","careers_url":"https://acme.recruitee.com/o/old"}]}`)

	got, err := Recruitee{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d jobs, want 1 (unpublished offers must be skipped)", len(got))
	}
	j := got[0]
	if j.ExternalID != "77" || j.WorkMode != "hybrid" || j.Location != "Amsterdam, Netherlands" ||
		j.Description != "Translate Native Arabic" || j.PostedAt == nil {
		t.Fatalf("unexpected job: %+v", j)
	}
}

func TestSmartRecruitersPages(t *testing.T) {
	const total = 150 // two pages: 100 + 50
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/companies/Acme/postings" {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		end := min(offset+srPageSize, total)
		items := ""
		for i := offset; i < end; i++ {
			if items != "" {
				items += ","
			}
			items += fmt.Sprintf(`{"id":"%d","name":"Job %d","releasedDate":"2026-12-01T10:00:00.000Z",
				"location":{"city":"Lyon","country":"fr","remote":%t}}`, i, i, i == 0)
		}
		fmt.Fprintf(w, `{"totalFound":%d,"content":[%s]}`, total, items)
	}))
	defer srv.Close()

	got, err := SmartRecruiters{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != total || calls.Load() != 2 {
		t.Fatalf("got %d jobs in %d requests, want %d in 2", len(got), calls.Load(), total)
	}
	if got[0].WorkMode != "remote" || got[1].WorkMode != "unknown" ||
		got[0].URL != "https://jobs.smartrecruiters.com/Acme/0" || got[0].Location != "Lyon, fr" {
		t.Fatalf("unexpected jobs: %+v / %+v", got[0], got[1])
	}
}

func TestSmartRecruitersRefusesPartialLists(t *testing.T) {
	// A company that never stops returning full pages: returning the first 3,000 would
	// make the scanner close the rest, so the source must return an error instead.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		items := ""
		for i := 0; i < srPageSize; i++ {
			if items != "" {
				items += ","
			}
			items += fmt.Sprintf(`{"id":"%d","name":"Job"}`, offset+i)
		}
		fmt.Fprintf(w, `{"totalFound":999999,"content":[%s]}`, items)
	}))
	defer srv.Close()

	if _, err := (SmartRecruiters{Client: testClient(), BaseURL: srv.URL}).Fetch(context.Background(), "Acme", "Acme"); err == nil {
		t.Fatal("expected an error when a company has more postings than the cap")
	}
}

func TestNewSourcesRejectBadSlugs(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1) }))
	defer srv.Close()

	all := map[string]Source{
		"ashby":           Ashby{Client: testClient(), BaseURL: srv.URL},
		"workable":        Workable{Client: testClient(), BaseURL: srv.URL},
		"smartrecruiters": SmartRecruiters{Client: testClient(), BaseURL: srv.URL},
		"recruitee":       Recruitee{Client: testClient(), BaseURL: srv.URL},
	}
	bad := []string{"", "..", "a/b", "../admin", "acme?x=1", "user@evil.com", "a b", "acme#x"}
	for name, src := range all {
		for _, slug := range bad {
			if _, err := src.Fetch(context.Background(), "X", slug); err == nil {
				t.Errorf("%s accepted slug %q", name, slug)
			}
		}
	}
	// Recruitee puts the slug in the hostname, so dots and underscores are refused too.
	for _, slug := range []string{"acme.evil.com", "acme_co", "-acme", "acme-"} {
		if _, err := all["recruitee"].Fetch(context.Background(), "X", slug); err == nil {
			t.Errorf("recruitee accepted slug %q", slug)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("bad slugs caused %d requests", calls.Load())
	}
}
