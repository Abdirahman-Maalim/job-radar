package web

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/classify"
	"github.com/Abdirahman-Maalim/job-radar/internal/listings"
)

// perPage is how many jobs one language page shows.
const perPage = 50

// JobPages serves the public job pages (/jobs, /jobs/somali), the sitemap and robots.txt.
// They are rebuilt every few minutes and served from memory, so visitors and search
// engines never cause a database query.
type JobPages struct {
	site  Site
	index *template.Template
	lang  *template.Template
	built atomic.Pointer[map[string][]byte] // path -> body; nil until the first build
}

type jobView struct{ Title, Meta, Services, Posted, URL string }

type langView struct {
	Slug, Name string
	Total      int
	Jobs       []jobView // the newest perPage
	newest     time.Time
}

// NewJobPages prepares the templates. The pages answer 503 until the first Build.
func NewJobPages(site Site) (*JobPages, error) { return newJobPages(site, files) }

func newJobPages(site Site, fsys fs.FS) (*JobPages, error) {
	p := &JobPages{site: site}
	var err error
	if p.index, err = template.ParseFS(fsys, "templates/base.html", "templates/jobs.html"); err != nil {
		return nil, fmt.Errorf("web: parse jobs: %w", err)
	}
	if p.lang, err = template.ParseFS(fsys, "templates/base.html", "templates/jobs-language.html"); err != nil {
		return nil, fmt.Errorf("web: parse jobs-language: %w", err)
	}
	return p, nil
}

// Loop builds the pages now and then every interval, until ctx ends. When a build fails
// the last good pages stay up.
func (p *JobPages) Loop(ctx context.Context, load func(context.Context) ([]listings.Job, error), every time.Duration, logger *slog.Logger) {
	for {
		wait := every
		loadCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		list, err := load(loadCtx)
		cancel()
		if err == nil {
			err = p.Build(list)
		}
		if err != nil && ctx.Err() == nil {
			logger.Error("job pages not rebuilt", "err", err)
			wait = min(every, time.Minute)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Build renders every page from the open jobs, newest first, and swaps them in together.
func (p *JobPages) Build(list []listings.Job) error {
	pages := map[string][]byte{}
	var open []*langView // languages with at least one job
	for slug, code := range classify.LanguageSlugs() {
		v := languageView(slug, code, list)
		data := map[string]any{
			"Title": v.Name + " interpreter, translator and AI training jobs",
			"Description": fmt.Sprintf("Open %s language jobs from employers' own careers pages: interpreting, translation, transcription and AI training. Get new ones by email.",
				v.Name),
			"Canonical": p.site.BaseURL + "/jobs/" + slug, "NoIndex": v.Total == 0, "Language": v,
		}
		body, err := p.render(p.lang, data)
		if err != nil {
			return err
		}
		pages["/jobs/"+slug] = body
		if v.Total > 0 {
			open = append(open, v)
		}
	}
	sort.Slice(open, func(i, j int) bool { return open[i].Name < open[j].Name })

	body, err := p.render(p.index, map[string]any{
		"Title":       "Language jobs by language",
		"Description": "Open interpreting, translation, transcription and AI training jobs, listed by language.",
		"Canonical":   p.site.BaseURL + "/jobs", "Languages": open,
	})
	if err != nil {
		return err
	}
	pages["/jobs"] = body
	if pages["/sitemap.xml"], err = p.sitemap(open); err != nil {
		return err
	}
	p.built.Store(&pages)
	return nil
}

func (p *JobPages) render(t *template.Template, data map[string]any) ([]byte, error) {
	data["Site"], data["Year"] = p.site, time.Now().Year()
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, "base", data); err != nil {
		return nil, fmt.Errorf("web: render job pages: %w", err)
	}
	return b.Bytes(), nil
}

// languageView picks one language's jobs. Nearly every job mentions English, so the
// English page lists only the jobs that ask for nothing else.
func languageView(slug, code string, list []listings.Job) *langView {
	v := &langView{Slug: slug, Name: classify.LanguageName(code)}
	seen := map[[3]string]bool{}
	for _, j := range list {
		if !hasLanguage(j.Languages, code) {
			continue
		}
		// The same ad posted twice is shown once.
		key := [3]string{j.Title, j.Company, j.Location}
		if seen[key] {
			continue
		}
		seen[key] = true
		v.Total++
		if j.FirstSeenAt.After(v.newest) {
			v.newest = j.FirstSeenAt
		}
		if len(v.Jobs) < perPage {
			v.Jobs = append(v.Jobs, viewOf(j))
		}
	}
	return v
}

func hasLanguage(languages []string, code string) bool {
	if code == "en" {
		return len(languages) == 1 && languages[0] == "en"
	}
	for _, l := range languages {
		if l == code {
			return true
		}
	}
	return false
}

var serviceNames = map[string]string{"interpreting": "Interpreting", "translation": "Translation",
	"transcription": "Transcription", "ai_training": "AI training"}

var modeNames = map[string]string{"remote": "Remote", "onsite": "On-site", "hybrid": "Hybrid"}

func viewOf(j listings.Job) jobView {
	meta := []string{j.Company}
	if j.Location != "" {
		meta = append(meta, j.Location)
	}
	if m := modeNames[j.WorkMode]; m != "" && !strings.Contains(strings.ToLower(j.Location), strings.ToLower(m)) {
		meta = append(meta, m)
	}
	var services []string
	for _, s := range j.ServiceTypes {
		if n := serviceNames[s]; n != "" {
			services = append(services, n)
		}
	}
	v := jobView{Title: j.Title, Meta: strings.Join(meta, " · "),
		Services: strings.Join(services, ", "), URL: j.URL}
	if j.PostedAt != nil {
		v.Posted = j.PostedAt.UTC().Format("2 Jan 2006")
	}
	return v
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

// sitemap lists the home page, the language list and each language that has jobs.
func (p *JobPages) sitemap(open []*langView) ([]byte, error) {
	urls := []sitemapURL{{Loc: p.site.BaseURL + "/"}, {Loc: p.site.BaseURL + "/jobs"}}
	for _, v := range open {
		urls = append(urls, sitemapURL{Loc: p.site.BaseURL + "/jobs/" + v.Slug, LastMod: v.newest.UTC().Format(time.DateOnly)})
	}
	body, err := xml.Marshal(struct {
		XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []sitemapURL `xml:"url"`
	}{URLs: urls})
	if err != nil {
		return nil, fmt.Errorf("web: sitemap: %w", err)
	}
	return append([]byte(xml.Header), body...), nil
}

// Register adds the job page routes.
func (p *JobPages) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /jobs", p.serve)
	mux.HandleFunc("GET /jobs/{language}", p.serve)
	mux.HandleFunc("GET /sitemap.xml", p.serve)
	mux.HandleFunc("GET /robots.txt", p.robots)
}

func (p *JobPages) serve(w http.ResponseWriter, r *http.Request) {
	pages := p.built.Load()
	if pages == nil {
		w.Header().Set("Retry-After", "30")
		http.Error(w, "The job list is loading. Please try again in a moment.", http.StatusServiceUnavailable)
		return
	}
	body, ok := (*pages)[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	hd := w.Header()
	hd.Set("Content-Security-Policy", PageCSP)
	hd.Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Path == "/sitemap.xml" {
		hd.Set("Content-Type", "application/xml; charset=utf-8")
	}
	hd.Set("Cache-Control", "public, max-age=600")
	_, _ = w.Write(body)
}

// robots allows everything except the API. Pages opened from email links are kept out of
// search by their own noindex tag, which a search engine must be able to read.
func (p *JobPages) robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = fmt.Fprintf(w, "User-agent: *\nDisallow: /api/\n\nSitemap: %s/sitemap.xml\n", p.site.BaseURL)
}
