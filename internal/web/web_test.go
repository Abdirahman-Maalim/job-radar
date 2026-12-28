package web

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// testFS is the real templates plus stand-in assets, so these tests don't need a build.
func testFS(t *testing.T, skip string) fs.FS {
	t.Helper()
	m := fstest.MapFS{}
	tmpl, err := fs.Glob(files, "templates/*.html")
	if err != nil || len(tmpl) == 0 {
		t.Fatalf("templates: %v %v", tmpl, err)
	}
	for _, name := range tmpl {
		b, _ := fs.ReadFile(files, name)
		m[name] = &fstest.MapFile{Data: b}
	}
	for _, name := range []string{"site.css", "icon.svg", "logo.svg", "home.js", "confirm.js", "unsubscribe.js", "delete.js", "manage.js", "billing-done.js"} {
		if name != skip {
			m["assets/"+name] = &fstest.MapFile{Data: []byte("/* " + name + " */")}
		}
	}
	m["assets/README.txt"] = &fstest.MapFile{Data: []byte("not served")}
	return m
}

func serve(t *testing.T, site Site) *http.ServeMux {
	t.Helper()
	return serveWith(t, site, "")
}

func serveWith(t *testing.T, site Site, countryHeader string) *http.ServeMux {
	t.Helper()
	h, err := newHandler(site, testFS(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	h.countryHeader = countryHeader
	mux := http.NewServeMux()
	h.Register(mux)
	return mux
}

func get(mux *http.ServeMux, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestPagesRender(t *testing.T) {
	mux := serve(t, Site{Name: "Tom & Jerry Jobs", FreePairs: 2, PaidPairs: 6})
	for path, want := range map[string]string{
		"/":             `/assets/home.js`,
		"/confirm":      `/assets/confirm.js`,
		"/unsubscribe":  `/assets/unsubscribe.js`,
		"/privacy":      `Privacy notice`,
		"/manage":       `/assets/manage.js`,
		"/delete":       `/assets/delete.js`,
		"/billing/done": `Thank you!`,
	} {
		rec := get(mux, path)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("%s: %d, want %q in the page", path, rec.Code, want)
		}
		if rec.Header().Get("Content-Security-Policy") != PageCSP {
			t.Errorf("%s: CSP = %q", path, rec.Header().Get("Content-Security-Policy"))
		}
		if !strings.Contains(body, "Tom &amp; Jerry Jobs") || strings.Contains(body, "Tom & Jerry") {
			t.Errorf("%s: the site name isn't escaped", path)
		}
		if strings.Contains(body, "<script>") || strings.Contains(body, " style=") || strings.Contains(body, " onclick=") {
			t.Errorf("%s: inline script or style; the CSP would block it", path)
		}
	}
}

func TestSignupAndSettingsOfferTheSameChoices(t *testing.T) {
	mux := serve(t, Site{Name: "TJ", FreePairs: 2, PaidPairs: 6, PriceMonthKES: 650, PriceYearKES: 6900, PriceMonthUSD: 5, PriceYearUSD: 53})
	home, manage := get(mux, "/").Body.String(), get(mux, "/manage").Body.String()
	for _, want := range []string{`data-chips="service_types"`, `id="from-picker"`, `id="country-picker"`,
		`data-chips="work_modes"`, `data-chips="work_types"`, `data-value="ai_training"`, `data-chips="alert_frequency"`} {
		if !strings.Contains(home, want) || !strings.Contains(manage, want) {
			t.Errorf("%q must be on both the sign-up form and the settings page", want)
		}
	}
	if !strings.Contains(manage, `id="plan-box"`) || !strings.Contains(manage, `data-chips="method"`) {
		t.Error("billing on: the settings page needs the plan box")
	}
	off := get(serve(t, Site{Name: "TJ", FreePairs: 2, PaidPairs: 6}), "/manage").Body.String()
	if strings.Contains(off, `id="plan-box"`) {
		t.Error("billing off: no plan box on the settings page")
	}
}

// The home page says "over 200 companies": the seed files must keep that true.
func TestHomePageClaims(t *testing.T) {
	home := get(serve(t, Site{Name: "TJ", FreePairs: 1, PaidPairs: 6}), "/").Body.String()
	for _, want := range []string{"over 200 companies", "<li>1 language pair</li>", `id="start-from"`, `id="start-into"`} {
		if !strings.Contains(home, want) {
			t.Errorf("home page: %q missing", want)
		}
	}
	for _, no := range []string{"undreds", "every few minutes", "Jooble", "Adzuna"} {
		if strings.Contains(home, no) {
			t.Errorf("home page still says %q", no)
		}
	}
	names := map[string]bool{}
	row := regexp.MustCompile(`\('([^']+)',\s*'[a-z]+',\s*'[^']+'\)`)
	for _, file := range []string{"companies.sql", "discovered.sql"} {
		b, err := os.ReadFile("../../db/seed/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range row.FindAllStringSubmatch(string(b), -1) {
			names[strings.ToLower(m[1])] = true
		}
	}
	if len(names) <= 200 {
		t.Errorf("db/seed has %d companies, but the home page says over 200", len(names))
	}
}

func TestBillingDecidesThePlanChoice(t *testing.T) {
	off := get(serve(t, Site{Name: "TJ", FreePairs: 2, PaidPairs: 6}), "/").Body.String()
	if !strings.Contains(off, "Coming soon") || strings.Contains(off, `data-chips="plan"`) {
		t.Error("billing off: the paid plan must show as coming soon, with no plan choice")
	}
	on := get(serve(t, Site{Name: "TJ", FreePairs: 2, PaidPairs: 6, PriceMonthKES: 650, PriceYearKES: 6900, PriceMonthUSD: 5, PriceYearUSD: 53}), "/").Body.String()
	for _, want := range []string{`data-chips="plan"`, ">$0<", ">$5<", ">$53<", `data-billing="on"`} {
		if !strings.Contains(on, want) {
			t.Errorf("billing on: %q missing", want)
		}
	}
}

func TestOnlyKnownFilesAreServed(t *testing.T) {
	mux := serve(t, Site{Name: "TJ"})
	for _, path := range []string{"/nope", "/assets/missing.js", "/assets/README.txt", "/assets/../web.go",
		"/assets/%2e%2e%2fweb.go", "/templates/base.html", "/confirm/extra"} {
		if rec := get(mux, path); rec.Code == http.StatusOK {
			t.Errorf("%s: 200, want not found", path)
		}
	}
	if rec := get(mux, "/assets/home.js"); rec.Code != http.StatusOK ||
		rec.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Errorf("home.js: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

// A new page must never run with a script or style the browser kept from an older release.
func TestAssetsAreVersioned(t *testing.T) {
	mux := serve(t, Site{Name: "TJ"})
	home := get(mux, "/").Body.String()
	for _, name := range []string{"site.css", "icon.svg", "logo.svg", "home.js"} {
		url := "/assets/" + name + "?v=" + version([]byte("/* "+name+" */"))
		if !strings.Contains(home, `"`+url+`"`) || strings.Contains(home, "/assets/"+name+`"`) {
			t.Errorf("home page: want %s with its version only", name)
		}
		for path, want := range map[string]string{
			url: "public, max-age=31536000, immutable", "/assets/" + name: "no-cache", "/assets/" + name + "?v=older": "no-cache"} {
			if got := get(mux, path).Header().Get("Cache-Control"); got != want {
				t.Errorf("%s: Cache-Control = %q, want %q", path, got, want)
			}
		}
	}
}

func TestMissingBuildStopsStartup(t *testing.T) {
	if _, err := newHandler(Site{Name: "TJ"}, testFS(t, "home.js")); err == nil ||
		!strings.Contains(err.Error(), "make web") {
		t.Fatalf("err = %v, want a clear 'run make web' error", err)
	}
}

func TestMPesaOnlyForVisitorsInKenya(t *testing.T) {
	site := Site{Name: "TJ", FreePairs: 2, PaidPairs: 6, PriceMonthKES: 650, PriceYearKES: 6900, PriceMonthUSD: 5, PriceYearUSD: 53}
	mux := serveWith(t, site, "CF-IPCountry")
	page := func(country string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if country != "" {
			req.Header.Set("CF-IPCountry", country)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	ke := page("KE")
	if !strings.Contains(ke.Body.String(), "M-Pesa") || !strings.Contains(ke.Body.String(), `data-method="mobile_money"`) {
		t.Error("Kenya: M-Pesa missing")
	}
	if body := ke.Body.String(); !strings.Contains(body, ">KES 650<") || strings.Contains(body, "$") || strings.Contains(body, `data-method="card"`) {
		t.Error("Kenya: want prices in shillings only, and M-Pesa as the only way to pay")
	}
	if ke.Header().Get("Vary") != "CF-IPCountry" {
		t.Errorf("Vary = %q; caches would mix the two versions", ke.Header().Get("Vary"))
	}
	for _, c := range []string{"NG", "US", "", "ke-but-not-really"} {
		if body := page(c).Body.String(); strings.Contains(body, "M-Pesa") || strings.Contains(body, "mobile_money") || strings.Contains(body, "KES") {
			t.Errorf("country %q: M-Pesa or shillings shown", c)
		}
	}
	// Without a configured header nobody is treated as being in Kenya, whatever they send.
	plain := serve(t, site)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("CF-IPCountry", "KE")
	rec := httptest.NewRecorder()
	plain.ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "M-Pesa") {
		t.Error("no header configured: a visitor's own header must not switch the page")
	}
}
