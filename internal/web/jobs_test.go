package web

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/listings"
)

func jobPages(t *testing.T) (*JobPages, *http.ServeMux) {
	t.Helper()
	p, err := newJobPages(Site{Name: "TJ", BaseURL: "https://jobs.example"}, testFS(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	p.Register(mux)
	return p, mux
}

func TestJobPages(t *testing.T) {
	p, mux := jobPages(t)
	if rec := get(mux, "/jobs"); rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Errorf("before the first build: %d", rec.Code)
	}
	posted := time.Date(2026, 12, 20, 23, 0, 0, 0, time.UTC)
	somali := listings.Job{Title: "Somali <b>Interpreter</b>", Company: "Acme & Co", Location: "Columbus, OH", WorkMode: "remote",
		URL: "https://example.com/1?a=1&b=2", ServiceTypes: []string{"interpreting", "ai_training"}, Languages: []string{"en", "so"},
		PostedAt: &posted, FirstSeenAt: posted}
	english := listings.Job{Title: "Transcriber", Company: "Beta", WorkMode: "unknown", URL: "https://example.com/2",
		ServiceTypes: []string{"transcription"}, Languages: []string{"en"}, FirstSeenAt: posted}
	inPlace := somali
	inPlace.Title, inPlace.Location = "Somali Rater", "Remote, Kenya"
	if err := p.Build([]listings.Job{somali, somali, inPlace, english}); err != nil {
		t.Fatal(err)
	}

	rec := get(mux, "/jobs/somali")
	body := rec.Body.String()
	for _, want := range []string{"Somali &lt;b&gt;Interpreter&lt;/b&gt;", `href="https://example.com/1?a=1&amp;b=2" rel="nofollow noopener"`,
		"Acme &amp; Co · Columbus, OH · Remote", "Interpreting, AI training", "Posted 20 Dec 2026", "2 open jobs.", "<span>Acme &amp; Co · Remote, Kenya</span>",
		`<link rel="canonical" href="https://jobs.example/jobs/somali">`} {
		if !strings.Contains(body, want) {
			t.Errorf("somali page: %q missing", want)
		}
	}
	if rec.Code != http.StatusOK || strings.Contains(body, "Transcriber") || strings.Contains(body, "noindex") || strings.Contains(body, "<script") {
		t.Errorf("somali page: %d, or it holds something it shouldn't", rec.Code)
	}
	if rec.Header().Get("Content-Security-Policy") != PageCSP {
		t.Error("somali page: no CSP")
	}
	if body := get(mux, "/jobs/english").Body.String(); !strings.Contains(body, "Transcriber") || strings.Contains(body, "Interpreter&lt;") {
		t.Error("the English page lists only jobs that need no other language")
	}
	// A language without jobs has a page, but search engines aren't sent to it.
	if rec := get(mux, "/jobs/welsh"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `content="noindex"`) {
		t.Errorf("welsh: %d", rec.Code)
	}
	if index := get(mux, "/jobs").Body.String(); !strings.Contains(index, `href="/jobs/somali"`) || strings.Contains(index, "/jobs/welsh") {
		t.Error("the list shows languages with jobs, and only those")
	}
	for _, path := range []string{"/jobs/klingon", "/jobs/Somali", "/jobs/somali/x", "/jobs/%2e%2e%2fjobs"} {
		if rec := get(mux, path); rec.Code == http.StatusOK {
			t.Errorf("%s: 200, want not found", path)
		}
	}

	sitemap := get(mux, "/sitemap.xml")
	if !strings.HasPrefix(sitemap.Header().Get("Content-Type"), "application/xml") ||
		!strings.Contains(sitemap.Body.String(), "<url><loc>https://jobs.example/jobs/somali</loc><lastmod>2026-12-20</lastmod></url>") ||
		strings.Contains(sitemap.Body.String(), "welsh") {
		t.Errorf("sitemap: %s", sitemap.Body.String())
	}
	if robots := get(mux, "/robots.txt").Body.String(); !strings.Contains(robots, "Sitemap: https://jobs.example/sitemap.xml") {
		t.Errorf("robots.txt: %s", robots)
	}
}

func TestLanguagePageShowsTheNewestFifty(t *testing.T) {
	p, mux := jobPages(t)
	var list []listings.Job
	for i := range 60 {
		list = append(list, listings.Job{Title: fmt.Sprintf("Job %02d", i), Company: "A", URL: "https://example.com", Languages: []string{"so"}})
	}
	if err := p.Build(list); err != nil {
		t.Fatal(err)
	}
	body := get(mux, "/jobs/somali").Body.String()
	if !strings.Contains(body, "The newest 50 of 60 open jobs.") || !strings.Contains(body, "Job 49") || strings.Contains(body, "Job 50") {
		t.Error("want the first 50 jobs and the full count")
	}
}

func TestAFailedRebuildKeepsTheOldPages(t *testing.T) {
	p, mux := jobPages(t)
	if err := p.Build(nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.Loop(ctx, func(context.Context) ([]listings.Job, error) {
		cancel()
		return nil, errors.New("database down")
	}, time.Hour, slog.New(slog.DiscardHandler))
	if rec := get(mux, "/jobs"); rec.Code != http.StatusOK {
		t.Errorf("/jobs after a failed rebuild: %d", rec.Code)
	}
}

func TestPagesFromEmailLinksStayOutOfSearch(t *testing.T) {
	mux := serve(t, Site{Name: "TJ", BaseURL: "https://jobs.example"})
	for path, indexed := range map[string]bool{"/": true, "/privacy": true, "/manage": false, "/delete": false, "/confirm": false, "/unsubscribe": false, "/billing/done": false} {
		body := get(mux, path).Body.String()
		if strings.Contains(body, `content="noindex"`) == indexed || strings.Contains(body, `rel="canonical"`) != indexed {
			t.Errorf("%s: in search = %v expected", path, indexed)
		}
	}
}
