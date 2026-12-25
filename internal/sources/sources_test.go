package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testClient() *Client {
	c := newClient(true) // fake servers run on 127.0.0.1
	c.Backoff = time.Millisecond
	return c
}

func TestGetJSONRetriesServerErrors(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	var got struct {
		OK bool `json:"ok"`
	}
	if err := testClient().GetJSON(context.Background(), srv.URL, &got); err != nil || !got.OK {
		t.Fatalf("err=%v ok=%v", err, got.OK)
	}
	if calls.Load() != 3 {
		t.Fatalf("calls = %d, want 3", calls.Load())
	}
}

func TestGetJSONDoesNotRetryNotFound(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.NotFound(w, nil)
	}))
	defer srv.Close()

	var v any
	if err := testClient().GetJSON(context.Background(), srv.URL, &v); err == nil {
		t.Fatal("expected an error")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestGetJSONRejectsHugeBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":"` + strings.Repeat("x", 1000) + `"}`))
	}))
	defer srv.Close()

	c := testClient()
	c.MaxBody = 100
	var v any
	if err := c.GetJSON(context.Background(), srv.URL, &v); !errors.Is(err, ErrTooLarge) || errors.Is(err, ErrUnexpectedBody) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestGreenhouseFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/boards/acme/jobs" || r.URL.Query().Get("content") != "true" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"jobs":[{"id":42,"title":"Somali Interpreter",
			"absolute_url":"https://boards.greenhouse.io/acme/jobs/42",
			"updated_at":"2026-12-01T10:00:00-05:00",
			"content":"&lt;p&gt;Remote &amp;amp; flexible&lt;/p&gt;&lt;script&gt;x()&lt;/script&gt;",
			"location":{"name":"Remote - US"}}]}`))
	}))
	defer srv.Close()

	got, err := Greenhouse{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d jobs, want 1", len(got))
	}
	j := got[0]
	if j.ExternalID != "42" || j.Title != "Somali Interpreter" || j.Location != "Remote - US" || j.CompanyName != "Acme" {
		t.Fatalf("unexpected job: %+v", j)
	}
	if j.Description != "Remote & flexible" {
		t.Fatalf("description = %q", j.Description)
	}
	if j.PostedAt == nil {
		t.Fatal("PostedAt should be set")
	}
}

func TestLeverFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v0/postings/acme" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`[{"id":"abc-123","text":"Swahili Translator",
			"hostedUrl":"https://jobs.lever.co/acme/abc-123","createdAt":1764583200000,
			"workplaceType":"remote","descriptionPlain":"Translate documents.","additionalPlain":"Freelance.",
			"categories":{"location":"Nairobi","allLocations":["Nairobi","Remote"]}}]`))
	}))
	defer srv.Close()

	got, err := Lever{Client: testClient(), BaseURL: srv.URL}.Fetch(context.Background(), "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d jobs, want 1", len(got))
	}
	j := got[0]
	if j.Location != "Nairobi, Remote" || j.WorkMode != "remote" || j.Description != "Translate documents. Freelance." {
		t.Fatalf("unexpected job: %+v", j)
	}
}

func TestBadSlugsNeverReachTheNetwork(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1) }))
	defer srv.Close()

	for _, slug := range []string{"", "..", "a/b", "../admin", "acme?x=1", "user@evil.com", "a b"} {
		if _, err := (Greenhouse{Client: testClient(), BaseURL: srv.URL}).Fetch(context.Background(), "X", slug); err == nil {
			t.Fatalf("greenhouse accepted slug %q", slug)
		}
		if _, err := (Lever{Client: testClient(), BaseURL: srv.URL}).Fetch(context.Background(), "X", slug); err == nil {
			t.Fatalf("lever accepted slug %q", slug)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("bad slugs caused %d requests", calls.Load())
	}
}
func TestPublicOnly(t *testing.T) {
	cases := map[string]bool{ // address -> allowed?
		"8.8.8.8:443":           true,
		"[2606:4700::1111]:443": true,
		"8.8.8.8:5432":          false, // database port
		"127.0.0.1:443":         false, // loopback
		"10.0.0.5:443":          false, // private network
		"169.254.169.254:80":    false, // cloud metadata service
		"100.101.102.103:443":   false, // Tailscale / CGNAT
		"[::1]:443":             false,
		"[fd00::1]:443":         false,
		"0.1.2.3:443":           false,
	}
	for addr, allowed := range cases {
		err := publicOnly("tcp", addr, nil)
		if (err == nil) != allowed {
			t.Errorf("%s: allowed=%v, err=%v", addr, allowed, err)
		}
	}
}

func TestProductionClientCannotReachLocalServers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c := NewClient() // the real, locked-down client
	c.Backoff = time.Millisecond
	var v any
	if err := c.GetJSON(context.Background(), srv.URL, &v); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("expected the request to be blocked, got %v", err)
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	cases := map[string]time.Duration{
		"":                              0,
		"5":                             5 * time.Second,
		"0":                             0,
		"-3":                            0,
		"3600":                          maxRetryAfter, // capped
		"soon":                          0,
		"Tue, 08 Dec 2026 12:00:20 GMT": 20 * time.Second,
		"Tue, 08 Dec 2026 11:00:00 GMT": 0, // in the past
	}
	for in, want := range cases {
		if got := retryAfter(in, now); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestGetJSONHonoursRetryAfter(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	start := time.Now()
	var v any
	if err := testClient().GetJSON(context.Background(), srv.URL, &v); err != nil {
		t.Fatal(err)
	}
	// testClient's own backoff is 1ms, so waiting ~1s proves the header was used.
	if waited := time.Since(start); waited < 900*time.Millisecond {
		t.Fatalf("retried after %v, want about 1s", waited)
	}
}

func TestBotCheckIsNeverRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	var got struct{}
	err := testClient().PostJSON(context.Background(), srv.URL, map[string]int{"limit": 20}, &got)
	if !errors.Is(err, ErrBotCheck) {
		t.Fatalf("err = %v, want ErrBotCheck", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d: a bot check must not be retried", calls.Load())
	}
}
