package discover

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
	"github.com/Abdirahman-Maalim/job-radar/internal/sources"
)

func TestCandidates(t *testing.T) {
	cases := []struct {
		name, site string
		want       []string
	}{
		{"Propio Language Services", "propio-ls.com",
			[]string{"propiolanguageservices", "propio-language-services", "propio", "propio-ls"}},
		{"Acolad Group", "", []string{"acoladgroup", "acolad-group", "acolad"}},
		{"Stratus Video (AMN Language Services)", "", []string{"stratusvideo", "stratus-video"}},
		{"Språkservice Sverige", "", []string{"sprakservicesverige", "sprakservice-sverige"}},
		{"t'works", "", []string{"tworks", "t-works"}},
		{"RWS", "https://www.rws.com/careers", []string{"rws"}},
		// "Language Services" alone would match unrelated companies.
		{"Language Services", "", []string{"languageservices", "language-services"}},
	}
	for _, c := range cases {
		if got := Candidates(c.name, c.site); !slices.Equal(got, c.want) {
			t.Errorf("Candidates(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestHost(t *testing.T) {
	good := map[string]string{
		"transperfect.com":                   "transperfect.com",
		"https://www.Lionbridge.com/careers": "lionbridge.com",
		"http://ai-media.tv":                 "ai-media.tv",
	}
	for in, want := range good {
		if got, ok := Host(in); !ok || got != want {
			t.Errorf("Host(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	// Only plain public hostnames: never an IP, a port, user info or localhost.
	for _, in := range []string{"", "localhost", "169.254.169.254", "example.com:8080",
		"user@example.com", "exa mple.com", "-bad.com", "example"} {
		if got, ok := Host(in); ok {
			t.Errorf("Host(%q) accepted as %q", in, got)
		}
	}
}

func TestFindLinks(t *testing.T) {
	page := `
		<a href="https://boards.greenhouse.io/acme">Jobs</a>
		<script src="https://boards.greenhouse.io/embed/job_board/js?for=acme2"></script>
		<a href="https://jobs.lever.co/acme-lever/123">x</a>
		<a href="https://jobs.ashbyhq.com/AcmeAshby">x</a>
		<a href="https://apply.workable.com/acme-w/j/ABC">x</a>
		<a href="https://acme-r.recruitee.com/o/translator">x</a>
		<a href="https://jobs.smartrecruiters.com/AcmeSR/123">x</a>
		<a href="https://acme-b.breezy.hr/p/abc">x</a>
		<a href="https://acme-hr.bamboohr.com/careers/41">x</a>
		<a href="https://acme-tt.teamtailor.com/jobs/123-translator">x</a>
		<a href="https://acme-p.jobs.personio.com/job/42">x</a>
		<a href="https://centific.wd1.myworkdayjobs.com/en-US/Centific_Global/job/x">x</a>
		<script>fetch("https://centific.wd1.myworkdayjobs.com/wday/cxs/centific/Centific_Global/jobs")</script>
		<a href="https://recruiting2.ultipro.com/SOR1001SORE/JobBoard/1fe5e40e-4e0c-4b11-86e3-9a8e1f396263/?q=">x</a>
		<a href="https://apply.workable.com/api/v1/widget">ignored</a>
		<a href="https://boards.greenhouse.io/acme">duplicate</a>`
	want := []Hit{
		{"greenhouse", "acme"}, {"greenhouse", "acme2"}, {"lever", "acme-lever"}, {"ashby", "AcmeAshby"},
		{"workable", "acme-w"}, {"recruitee", "acme-r"}, {"smartrecruiters", "AcmeSR"},
		{"breezy", "acme-b"}, {"bamboohr", "acme-hr"}, {"teamtailor", "acme-tt"}, {"personio", "acme-p"},
		{"workday", "centific.wd1.Centific_Global"}, {"ukg", "recruiting2.SOR1001SORE.1fe5e40e-4e0c-4b11-86e3-9a8e1f396263"},
	}
	if got := FindLinks(page); !slices.Equal(got, want) {
		t.Fatalf("FindLinks =\n%v\nwant\n%v", got, want)
	}
}

// fakeSource returns n jobs for the slugs in boards (case-insensitive), a 404 for any
// other slug, or err for every slug when err is set.
type fakeSource struct {
	boards map[string]int
	calls  *[]string
	ats    string
	err    error
}

func (f fakeSource) Fetch(_ context.Context, company, slug string) ([]jobs.Job, error) {
	*f.calls = append(*f.calls, f.ats+":"+slug)
	if f.err != nil {
		return nil, f.err
	}
	n, ok := f.boards[strings.ToLower(slug)]
	if !ok {
		return nil, fmt.Errorf("%s %s: %w", f.ats, slug, &sources.StatusError{Code: 404})
	}
	return make([]jobs.Job, n), nil
}

type fakePages map[string]string

func (p fakePages) GetPage(_ context.Context, url string, _ int64) (string, error) {
	if page, ok := p[url]; ok {
		return page, nil
	}
	return "", errors.New("status 404")
}

func newFinder(pages fakePages, boards map[string]map[string]int) (*Finder, *[]string) {
	calls := &[]string{}
	srcs := map[string]sources.Source{}
	for _, ats := range Order {
		srcs[ats] = fakeSource{boards: boards[ats], calls: calls, ats: ats}
	}
	return &Finder{Pages: pages, Sources: srcs}, calls
}

func TestFindPrefersCareersPageLinks(t *testing.T) {
	f, _ := newFinder(
		fakePages{"https://acme.com/careers": `<a href="https://apply.workable.com/acme-careers/">Open roles</a>`},
		map[string]map[string]int{
			"workable":   {"acme-careers": 4},
			"greenhouse": {"acme": 9}, // a name guess that would also "work": the link must win
		})
	res, status := f.Find(context.Background(), Company{Name: "Acme", Website: "acme.com"})
	if status != Found || res.ATS != "workable" || res.Slug != "acme-careers" || res.Jobs != 4 || res.Via != ViaLink {
		t.Fatalf("got %+v, %v", res, status)
	}
}

func TestFindChecksOnlyTheBoardTheListNames(t *testing.T) {
	f, calls := newFinder(nil, map[string]map[string]int{"breezy": {"acme-interpreters": 3}, "greenhouse": {"acme": 9}})
	res, status := f.Find(context.Background(), Company{Name: "Acme", Website: "https://acme-interpreters.breezy.hr"})
	if status != Found || res.ATS != "breezy" || res.Slug != "acme-interpreters" || res.Jobs != 3 || res.Via != ViaBoard {
		t.Fatalf("got %+v, %v", res, status)
	}
	if _, status := f.Find(context.Background(), Company{Name: "Acme", Website: "https://apply.workable.com/gone"}); status != NotFound || len(*calls) != 2 {
		t.Fatalf("empty board: status %v, calls %v; the name must not be guessed", status, *calls)
	}
}

func TestFindFallsBackToNameGuesses(t *testing.T) {
	f, _ := newFinder(fakePages{}, map[string]map[string]int{"ashby": {"acme": 3}})
	res, status := f.Find(context.Background(), Company{Name: "Acme Group"})
	if status != Found || res.ATS != "ashby" || res.Slug != "acme" || res.Via != ViaGuess {
		t.Fatalf("got %+v, %v", res, status)
	}
}

func TestFindIgnoresEmptyBoards(t *testing.T) {
	// SmartRecruiters answers 200 with 0 jobs for any slug: that must not count as found.
	f, calls := newFinder(fakePages{}, map[string]map[string]int{"smartrecruiters": {"acme": 0}})
	if res, status := f.Find(context.Background(), Company{Name: "Acme"}); status != NotFound {
		t.Fatalf("an empty board counted as %v: %+v", status, res)
	}
	if len(*calls) != len(Order) {
		t.Fatalf("expected one probe per ATS, got %v", *calls)
	}
}

func TestFindSkipsBadWebsites(t *testing.T) {
	// The website comes from a file a person edits; anything but a plain hostname is
	// ignored, so it can't be used to fetch internal addresses.
	pages := fakePages{"https://169.254.169.254/careers": `<a href="https://jobs.lever.co/evil">x</a>`}
	f, calls := newFinder(pages, map[string]map[string]int{"lever": {"evil": 1}})
	if _, status := f.Find(context.Background(), Company{Name: "Acme", Website: "169.254.169.254"}); status == Found {
		t.Fatal("followed a link from a page that should never have been fetched")
	}
	if slices.Contains(*calls, "lever:evil") {
		t.Fatal("probed a slug from a blocked website")
	}
}

func TestFindIsUnsureWhenRateLimited(t *testing.T) {
	// A 429 is not "no board": the company must be reported for a re-run, not dropped.
	f, _ := newFinder(fakePages{}, nil)
	f.Sources["workable"] = fakeSource{calls: &[]string{}, ats: "workable",
		err: fmt.Errorf("workable acme: %w", &sources.StatusError{Code: 429})}
	if _, status := f.Find(context.Background(), Company{Name: "Acme"}); status != Unsure {
		t.Fatalf("status = %v, want Unsure", status)
	}
}

func TestNoBoard(t *testing.T) {
	cases := map[error]bool{
		fmt.Errorf("x: %w", &sources.StatusError{Code: 404}):                      true,
		fmt.Errorf("x: %w", &sources.StatusError{Code: 410}):                      true,
		fmt.Errorf("x: %w", sources.ErrBadSlug):                                   true,
		fmt.Errorf("x: %w: %v", sources.ErrUnexpectedBody, "invalid character"):   true,
		fmt.Errorf("x: %w", &net.DNSError{Err: "no such host", IsNotFound: true}): true,
		fmt.Errorf("x: %w", sources.ErrTooLarge):                                  false,
		fmt.Errorf("x: %w", &sources.StatusError{Code: 429}):                      false,
		fmt.Errorf("x: %w", &sources.StatusError{Code: 503}):                      false,
		fmt.Errorf("x: %w", &sources.StatusError{Code: 403}):                      false,
		fmt.Errorf("x: %w", &net.DNSError{Err: "i/o timeout", IsTimeout: true}):   false,
		context.DeadlineExceeded:                                                  false,
	}
	for err, want := range cases {
		if got := noBoard(err); got != want {
			t.Errorf("noBoard(%v) = %v, want %v", err, got, want)
		}
	}
}

func TestLimitsPaceProbes(t *testing.T) {
	f, calls := newFinder(fakePages{}, nil)
	f.Limits = NewLimits(1000) // fast enough for a test, but every probe still waits its turn
	f.Find(context.Background(), Company{Name: "Acme"})
	if len(*calls) != len(Order) {
		t.Fatalf("probes = %v", *calls)
	}
}

func TestOnUnclearReportsTheCause(t *testing.T) {
	f, _ := newFinder(fakePages{}, nil)
	f.Sources["workable"] = fakeSource{calls: &[]string{}, ats: "workable",
		err: fmt.Errorf("workable acme: %w", &sources.StatusError{Code: 429})}
	var got []string
	f.OnUnclear = func(ats, slug string, err error) { got = append(got, ats+":"+slug+":"+err.Error()) }
	f.Find(context.Background(), Company{Name: "Acme"})
	// Only the 429 is unclear; the other ATS gave clear 404s and must not be reported.
	if len(got) != 1 || got[0] != "workable:acme:workable acme: status 429" {
		t.Fatalf("OnUnclear calls = %v", got)
	}
}

func TestWorkableIsSlower(t *testing.T) {
	l := NewLimits(2)
	if l["workable"].Limit() >= l["greenhouse"].Limit() {
		t.Fatalf("workable %v should be slower than greenhouse %v", l["workable"].Limit(), l["greenhouse"].Limit())
	}
}

func TestPauseAfterRepeatedRefusals(t *testing.T) {
	calls := &[]string{}
	f, _ := newFinder(fakePages{}, nil)
	f.Sources["workable"] = fakeSource{calls: calls, ats: "workable",
		err: fmt.Errorf("workable x: %w", &sources.StatusError{Code: 429})}
	f.PauseAfter = 2
	var paused []string
	f.OnPause = func(ats string) { paused = append(paused, ats) }

	for _, name := range []string{"Acme", "Beta", "Gamma", "Delta"} {
		if _, status := f.Find(context.Background(), Company{Name: name}); status != Unsure {
			t.Fatalf("%s: status = %v, want Unsure (Workable never answered)", name, status)
		}
	}
	// Two refusals pause Workable; the other companies must not touch it at all.
	if len(*calls) != 2 {
		t.Fatalf("workable probed %d times, want 2: %v", len(*calls), *calls)
	}
	if !slices.Equal(paused, []string{"workable"}) {
		t.Fatalf("OnPause calls = %v", paused)
	}
}

func TestClearAnswersResetStrikes(t *testing.T) {
	f, _ := newFinder(fakePages{}, nil)
	f.PauseAfter = 2
	f.record("ashby", false)
	f.record("ashby", true) // a clear answer in between: the API is fine again
	f.record("ashby", false)
	if f.isPaused("ashby") {
		t.Fatal("paused after refusals that were not in a row")
	}
}

func TestFindUnsupported(t *testing.T) {
	page := `<a href="https://careers-cyracom.icims.com/jobs/search">Jobs</a>
		<a href="https://jobs.jobvite.com/acme/jobs">More</a> <a href="https://boards.greenhouse.io/acme">GH</a>`
	got := FindUnsupported(page)
	if len(got) != 2 || got[0] != "icims" || got[1] != "jobvite" {
		t.Fatalf("got %v", got)
	}
	if got := FindUnsupported(`<a href="https://example.com/careers">x</a>`); len(got) != 0 {
		t.Fatalf("plain page: %v", got)
	}
}

func TestLinksOnlyReportsUnsupportedSystemsWithoutGuessing(t *testing.T) {
	f, calls := newFinder(
		fakePages{"https://acme.com/careers": `<a href="https://careers-acme.icims.com/jobs">Jobs</a>`},
		map[string]map[string]int{"greenhouse": {"acme": 3}}) // a guess would find this
	f.LinksOnly = true
	res, status := f.Find(context.Background(), Company{Name: "Acme", Website: "acme.com"})
	if status != NotFound || len(res.Unsupported) != 1 || res.Unsupported[0] != "icims" {
		t.Fatalf("got %+v, %v", res, status)
	}
	if len(*calls) != 0 {
		t.Fatalf("links-only mode guessed: %v", *calls)
	}
}
