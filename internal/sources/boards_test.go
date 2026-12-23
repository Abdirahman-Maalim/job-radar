package sources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A made-up key, obviously not real, so secret scanners (gitleaks) don't flag it.
const fakeKey = "test-key-not-real" // gitleaks:allow

func TestJoobleFetch(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/api/"+fakeKey {
			http.Error(w, "bad", http.StatusForbidden)
			return
		}
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		// Every search returns the same Somali job once (seen across searches = one job).
		_, _ = w.Write([]byte(`{"totalCount":2,"jobs":[
			{"id":-123456789,"title":"<b>Somali</b> Interpreter","location":"Columbus, OH","snippet":"Remote &amp; on-site",
			 "type":"Full-time","link":"https://jooble.org/desc/-123456789","company":"Acme Language","updated":"2026-12-10T09:30:00.0000000"},
			{"id":5,"title":"No company","location":"","snippet":"","link":"https://jooble.org/desc/5","company":"","updated":""}]}`))
	}))
	defer srv.Close()
	b := Jooble{Client: testClient(), Keys: map[string]string{"us": fakeKey}, BaseURL: srv.URL}
	got, err := b.Fetch(context.Background(), "Jooble (US)", "us")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || int(calls.Load()) != len(BoardQueries) {
		t.Fatalf("got %d jobs from %d calls", len(got), calls.Load())
	}
	j := got[0]
	if j.Source != "jooble" || j.ExternalID != "us:-123456789" || j.CompanyName != "Acme Language" || j.Title != "Somali Interpreter" ||
		j.EmploymentType != "Full-time" || j.PostedAt == nil || j.PostedAt.Day() != 10 || j.Description != "Remote & on-site" {
		t.Fatalf("job = %+v", j)
	}
	if _, err := b.Fetch(context.Background(), "Jooble (GB)", "gb"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("no key for gb: %v", err)
	}
}

// A key works only on the Jooble site of its own country.
func TestJoobleSite(t *testing.T) {
	for country, want := range map[string]string{
		"us": "https://jooble.org", "gb": "https://uk.jooble.org", "ke": "https://ke.jooble.org",
	} {
		if got := joobleSite(country); got != want {
			t.Errorf("%s: %s, want %s", country, got, want)
		}
	}
}

func TestAdzunaFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/v1/api/jobs/gb/search/1" || q.Get("app_id") != "id1" || q.Get("app_key") != "key1" || q.Get("what") == "" {
			http.Error(w, "bad", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"count":1,"results":[{"id":"4711","title":"Arabic <strong>Translator</strong>",
			"description":"Freelance work","redirect_url":"https://www.adzuna.co.uk/jobs/land/ad/4711?utm_medium=api",
			"created":"2026-12-09T08:00:00Z","contract_type":"contract","contract_time":"part_time",
			"company":{"display_name":"Lingo Ltd"},"location":{"display_name":"London","area":["UK","London"]}}]}`))
	}))
	defer srv.Close()
	b := Adzuna{Client: testClient(), AppID: "id1", AppKey: "key1", BaseURL: srv.URL}
	got, err := b.Fetch(context.Background(), "Adzuna (GB)", "gb")
	if err != nil || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
	j := got[0]
	if j.Source != "adzuna" || j.Title != "Arabic Translator" || j.Location != "London, UK" ||
		j.EmploymentType != "Part-Time Contract" || j.URL != "https://www.adzuna.co.uk/jobs/land/ad/4711?utm_medium=api" {
		t.Fatalf("job = %+v", j)
	}
	if _, err := (Adzuna{Client: testClient()}).Fetch(context.Background(), "x", "gb"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("no credentials: %v", err)
	}
}

// API keys travel in the URL, so no error may ever contain one.
func TestBoardErrorsNeverContainTheKey(t *testing.T) {
	c := testClient()
	c.HTTP.Timeout = 200 * time.Millisecond
	for name, fetch := range map[string]func() error{
		"jooble unreachable": func() error {
			_, err := Jooble{Client: c, Keys: map[string]string{"us": fakeKey}, BaseURL: "http://127.0.0.1:1"}.Fetch(context.Background(), "x", "us")
			return err
		},
		"adzuna unreachable": func() error {
			_, err := Adzuna{Client: c, AppID: "id1", AppKey: "notrealadzunakey", BaseURL: "http://127.0.0.1:1"}.Fetch(context.Background(), "x", "gb")
			return err
		},
	} {
		err := fetch()
		if err == nil {
			t.Fatalf("%s: expected an error", name)
		}
		if strings.Contains(err.Error(), fakeKey) || strings.Contains(err.Error(), "notrealadzunakey") || strings.Contains(err.Error(), "app_key") {
			t.Errorf("%s: the key leaked into the error: %v", name, err)
		}
	}
}

func TestParseJoobleKeys(t *testing.T) {
	keys, err := ParseJoobleKeys(" us:" + fakeKey + ", GB:" + fakeKey + " ")
	if err != nil || keys["us"] != fakeKey || keys["gb"] != fakeKey {
		t.Fatalf("%v %v", keys, err)
	}
	for _, bad := range []string{"usa:" + fakeKey, "us", "us:short", "us:" + fakeKey + "\nx"} {
		if _, err := ParseJoobleKeys(bad); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
	if keys, err := ParseJoobleKeys(""); err != nil || len(keys) != 0 {
		t.Error("empty must mean no keys")
	}
}

func TestLocalSearchWords(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Keywords string `json:"keywords"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		got = append(got, req.Keywords)
		_, _ = w.Write([]byte(`{"jobs":[]}`))
	}))
	defer srv.Close()
	b := Jooble{Client: testClient(), Keys: map[string]string{"de": fakeKey, "gb": fakeKey}, BaseURL: srv.URL}
	if _, err := b.Fetch(context.Background(), "x", "de"); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(BoardQueries)+2 || got[len(got)-2] != "Dolmetscher" || got[len(got)-1] != "Übersetzer" {
		t.Fatalf("Germany searched %q", got)
	}
	got = nil
	if _, err := b.Fetch(context.Background(), "x", "gb"); err != nil || len(got) != len(BoardQueries) {
		t.Fatalf("UK searched %q (%v)", got, err)
	}
}
