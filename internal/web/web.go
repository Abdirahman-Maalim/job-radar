// Package web serves the site: sign-up, confirm, unsubscribe and privacy pages. The HTML
// is Go templates, rendered once at start-up (so the site name and prices are escaped);
// the behaviour is TypeScript compiled into one small script per page (see web/ at the
// repository root), embedded in the binary with the stylesheet. Pages carry a strict
// Content Security Policy: only our own scripts and styles, nothing inline, no other sites.
//
// Links in emails carry their token after "#", which browsers never send to a server; the
// page scripts read it, remove it from the address bar, and send it to the API.
package web

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// assets holds the build output of web/ (make web). Only README.txt is committed, so
// the package compiles without Node; New refuses to start if a built file is missing.
//
//go:embed templates/*.html assets
var files embed.FS

// Site is what the pages need to know about this installation.
type Site struct {
	Name          string // e.g. "LanguageJobs"
	BaseURL       string // e.g. "https://jobs.example", for canonical links and the sitemap
	ContactEmail  string // shown on the privacy page; may be empty
	PriceMonthKES int64  // 0 when billing is off: the paid plan is shown as "coming soon"
	PriceYearKES  int64
	PriceMonthUSD int64
	PriceYearUSD  int64
	FreePairs     int // language pairs on the free plan
	PaidPairs     int
}

// Billing reports whether the paid plan can be bought.
func (s Site) Billing() bool {
	return s.PriceMonthKES > 0 && s.PriceYearKES > 0 && s.PriceMonthUSD > 0 && s.PriceYearUSD > 0
}

// Prices are what one visitor sees: shillings in Kenya, dollars everywhere else.
type Prices struct{ Free, Month, Year string }

func (s Site) prices(kenya bool) Prices {
	if kenya {
		return Prices{"KES 0", fmt.Sprint("KES ", s.PriceMonthKES), fmt.Sprint("KES ", s.PriceYearKES)}
	}
	return Prices{"$0", fmt.Sprint("$", s.PriceMonthUSD), fmt.Sprint("$", s.PriceYearUSD)}
}

type page struct {
	file, title, script string
	public              bool // may appear in search results; the others open from email links
}

// pages maps a URL path to its template, title and script.
var pages = map[string]page{
	"/":             {"index", "Interpreting, translation and AI training jobs in your inbox", "home.js", true},
	"/confirm":      {"confirm", "Confirm your email", "confirm.js", false},
	"/unsubscribe":  {"unsubscribe", "Unsubscribe", "unsubscribe.js", false},
	"/privacy":      {"privacy", "Privacy", "", true},
	"/manage":       {"manage", "My alerts", "manage.js", false},
	"/delete":       {"delete", "Delete your account", "delete.js", false},
	"/billing/done": {"billing-done", "Thank you", "billing-done.js", false},
}

// requiredAssets must exist besides each page's script.
var requiredAssets = []string{"site.css", "icon.svg", "logo.svg"}

// PageCSP allows our own scripts, styles and API calls, and nothing else. Payment pages
// are reached by a normal link to Paystack, which the policy doesn't need to allow.
const PageCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; " +
	"connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

// Handler serves the rendered pages and the built assets.
type Handler struct {
	// Each page is rendered twice: for visitors in Kenya (M-Pesa, shillings) and everyone else (card, dollars).
	pages         map[string]map[bool][]byte
	assets        map[string][]byte
	countryHeader string
}

// New renders every page from the embedded templates and assets. countryHeader names the
// request header that carries the visitor's country as set by the proxy in front of us
// (Cloudflare's CF-IPCountry); empty means unknown, and everyone sees the non-Kenya page.
// It only chooses wording: what anyone may actually pay with is checked by the API.
func New(site Site, countryHeader string) (*Handler, error) {
	h, err := newHandler(site, files)
	if h != nil {
		h.countryHeader = countryHeader
	}
	return h, err
}

func newHandler(site Site, fsys fs.FS) (*Handler, error) {
	h := &Handler{pages: map[string]map[bool][]byte{}, assets: map[string][]byte{}}
	entries, err := fs.ReadDir(fsys, "assets")
	if err != nil {
		return nil, fmt.Errorf("web: read assets: %w", err)
	}
	for _, e := range entries {
		if _, known := contentTypes[path.Ext(e.Name())]; !known || e.IsDir() {
			continue
		}
		b, err := fs.ReadFile(fsys, "assets/"+e.Name())
		if err != nil {
			return nil, err
		}
		h.assets[e.Name()] = b
	}
	need := append([]string{}, requiredAssets...)
	for _, p := range pages {
		if p.script != "" {
			need = append(need, p.script)
		}
	}
	for _, name := range need {
		if _, ok := h.assets[name]; !ok {
			return nil, fmt.Errorf("web: asset %s is missing: run make web", name)
		}
	}
	for route, p := range pages {
		t, err := parsePage(fsys, "templates/partials.html", "templates/"+p.file+".html")
		if err != nil {
			return nil, fmt.Errorf("web: parse %s: %w", p.file, err)
		}
		h.pages[route] = map[bool][]byte{}
		for _, kenya := range []bool{false, true} {
			var b bytes.Buffer
			data := map[string]any{"Site": site, "Title": p.title, "Script": p.script, "Year": time.Now().Year(), "Kenya": kenya, "Price": site.prices(kenya), "NoIndex": !p.public}
			if p.public {
				data["Canonical"] = site.BaseURL + route
			}
			if err := t.ExecuteTemplate(&b, "base", data); err != nil {
				return nil, fmt.Errorf("web: render %s: %w", p.file, err)
			}
			h.pages[route][kenya] = b.Bytes()
		}
	}
	return h, nil
}

// version changes whenever the file's content does.
func version(b []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(b))[:12]
}

// parsePage gives templates {{asset "name"}}: the file's address with its version, so a
// browser never runs a script or style it kept from an older release on a newer page.
func parsePage(fsys fs.FS, files ...string) (*template.Template, error) {
	asset := func(name string) (string, error) {
		b, err := fs.ReadFile(fsys, "assets/"+name)
		return "/assets/" + name + "?v=" + version(b), err
	}
	return template.New("base.html").Funcs(template.FuncMap{"asset": asset}).
		ParseFS(fsys, append([]string{"templates/base.html"}, files...)...)
}

// Register adds the page and asset routes. "/{$}" is the home page only, so unknown
// paths stay 404 instead of falling through to it.
func (h *Handler) Register(mux *http.ServeMux) {
	for route := range h.pages {
		pattern := "GET " + route
		if route == "/" {
			pattern = "GET /{$}"
		}
		mux.HandleFunc(pattern, h.page)
	}
	mux.HandleFunc("GET /assets/{file}", h.asset)
}

func (h *Handler) page(w http.ResponseWriter, r *http.Request) {
	variants, ok := h.pages[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	hd := w.Header()
	kenya := false
	if h.countryHeader != "" {
		kenya = strings.EqualFold(strings.TrimSpace(r.Header.Get(h.countryHeader)), "KE")
		hd.Set("Vary", h.countryHeader) // caches must keep the two versions apart
	}
	body := variants[kenya]
	hd.Set("Content-Security-Policy", PageCSP)
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", "no-cache")
	_, _ = w.Write(body)
}

var contentTypes = map[string]string{
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".svg":   "image/svg+xml",
	".woff2": "font/woff2",
}

// asset serves only files that were embedded, by exact name: no directories, no paths.
func (h *Handler) asset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	body, ok := h.assets[name]
	ctype, known := contentTypes[path.Ext(name)]
	if !ok || !known || strings.Contains(name, "/") {
		http.NotFound(w, r)
		return
	}
	hd := w.Header()
	hd.Set("Content-Security-Policy", PageCSP)
	hd.Set("Content-Type", ctype)
	// Kept for a year only when the address names this exact content. During a release a new
	// page can reach an old pod: that answer must not be kept.
	if path.Ext(name) == ".woff2" || r.URL.Query().Get("v") == version(body) { // font names carry a hash
		hd.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		hd.Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(body)
}
