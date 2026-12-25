// Package discover finds which applicant tracking system (ATS) a company posts its jobs on,
// and the company's ID (slug) there. It first looks for ATS links on the company's own
// careers pages, then tries slugs made from the company name. A guess only counts when
// the ATS returns at least one open job for it: some APIs answer 200 with an empty list
// for any slug, which would make every guess look right.
package discover

import (
	"context"
	"errors"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/Abdirahman-Maalim/job-radar/internal/sources"
)

// LinkOnly ATS ids can't be guessed from a company name (Workday's "tenant.wd1.site",
// UKG's tenant code and board UUID), so they are only taken from careers-page links.
var LinkOnly = []string{"workday", "ukg"}

// Order in which name guesses are tried on each ATS.
var Order = []string{"greenhouse", "lever", "ashby", "workable", "recruitee", "smartrecruiters", "breezy", "bamboohr",
	"teamtailor", "personio"}

// How the result was found. Name guesses can hit a different company with the same
// name, so they must be reviewed by a person before going into the seed data.
const (
	ViaLink  = "careers page link"
	ViaGuess = "name guess (check it)"
	ViaBoard = "board link"
)

type Company struct {
	Name    string
	Website string // optional: "transperfect.com", or the job board itself, "https://acme.breezy.hr"
}

// Status is the outcome of looking for one company.
type Status int

const (
	NotFound Status = iota // every probe got a clear "no board here"
	Found
	Unsure // nothing found, but some probes were rate-limited or failed: try again later
)

type Result struct {
	Company Company
	ATS     string
	Slug    string
	Jobs    int
	Via     string
	// Unsupported names careers systems linked from the company's pages that we can't
	// read yet ("icims", "taleo"): the report that decides which source to add next.
	Unsupported []string
}

// PageGetter fetches a web page; *sources.Client is the real one.
type PageGetter interface {
	GetPage(ctx context.Context, rawURL string, maxBytes int64) (string, error)
}

type Finder struct {
	Pages   PageGetter
	Sources map[string]sources.Source // keyed by ATS name, as in the scanner
	// Limits paces the probes per ATS. Discovery sends hundreds of guesses to the same
	// few APIs; without pacing they answer 429 and real boards look like misses.
	Limits map[string]*rate.Limiter
	// OnUnclear, if set, is told about every probe that got no clear answer, so the
	// cause (429, 503, timeout...) shows up in the logs instead of being guessed at.
	OnUnclear func(ats, slug string, err error)
	// PauseAfter stops probing an ATS for the rest of the run after this many unclear
	// answers in a row (0 = never). An API that keeps saying 429 has blocked us for a
	// while; waiting on every remaining guess only makes the run take hours.
	PauseAfter int
	// LinksOnly skips the name guesses: only careers-page links are followed. Fast, for
	// re-checking a list after its websites were filled in.
	LinksOnly bool
	// OnPause, if set, is told once when an ATS is paused.
	OnPause func(ats string)

	mu      sync.Mutex
	strikes map[string]int
	paused  map[string]bool
}

func (f *Finder) isPaused(ats string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.paused[ats]
}

// record counts unclear answers in a row per ATS and pauses the ATS at PauseAfter.
func (f *Finder) record(ats string, sure bool) {
	if f.PauseAfter <= 0 {
		return
	}
	f.mu.Lock()
	if f.strikes == nil {
		f.strikes, f.paused = map[string]int{}, map[string]bool{}
	}
	if sure {
		f.strikes[ats] = 0
		f.mu.Unlock()
		return
	}
	f.strikes[ats]++
	pauseNow := f.strikes[ats] >= f.PauseAfter && !f.paused[ats]
	if pauseNow {
		f.paused[ats] = true
	}
	f.mu.Unlock()
	if pauseNow && f.OnPause != nil {
		f.OnPause(ats)
	}
}

// slowerATS caps the rate for APIs that throttle long bursts. Workable answered
// a 125-company run with throttling, though it answers single requests fine.
var slowerATS = map[string]float64{"workable": 0.5}

// NewLimits allows perSecond probes per second to each ATS (less for slowerATS).
func NewLimits(perSecond float64) map[string]*rate.Limiter {
	out := map[string]*rate.Limiter{}
	for _, ats := range append(slices.Clone(Order), LinkOnly...) {
		r := perSecond
		if slow, ok := slowerATS[ats]; ok && slow < r {
			r = slow
		}
		out[ats] = rate.NewLimiter(rate.Limit(r), 1)
	}
	return out
}

const (
	maxPage      = 2 << 20         // read at most 2 MB of a careers page
	probeTimeout = 2 * time.Minute // room for retries that honour Retry-After
)

// careerPaths are tried on the company's website, in order.
var careerPaths = []string{"/careers", "/jobs", "/join-us", "/work-with-us", ""}

// hostRe accepts a plain public hostname only: no scheme, port, path, user info or IP.
var hostRe = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,24}$`)

// Find returns the first ATS board with open jobs. When nothing is found it says whether
// that is certain (NotFound) or whether some probes could not be completed (Unsure).
func (f *Finder) Find(ctx context.Context, c Company) (Result, Status) {
	var res Result
	var unsupported []string
	unsure := false
	tried := map[string]bool{}
	try := func(ats, slug, via string) bool {
		key := ats + ":" + strings.ToLower(slug)
		if tried[key] {
			return false
		}
		tried[key] = true
		n, sure := f.count(ctx, c.Name, ats, slug)
		if !sure {
			unsure = true
		}
		if n > 0 {
			res = Result{Company: c, ATS: ats, Slug: slug, Jobs: n, Via: via}
			return true
		}
		return false
	}

	// The list names the board itself: check that one and nothing else.
	if boards := FindLinks(c.Website); len(boards) > 0 {
		if try(boards[0].ATS, boards[0].Slug, ViaBoard) {
			return res, Found
		}
		if unsure {
			return Result{Company: c}, Unsure
		}
		return Result{Company: c}, NotFound
	}

	if host, okHost := Host(c.Website); okHost {
		for _, path := range careerPaths {
			if ctx.Err() != nil {
				return Result{}, Unsure
			}
			page, err := f.Pages.GetPage(ctx, "https://"+host+path, maxPage)
			if err != nil {
				continue
			}
			for _, h := range FindLinks(page) {
				if try(h.ATS, h.Slug, ViaLink) {
					return res, Found
				}
			}
			for _, name := range FindUnsupported(page) {
				if !slices.Contains(unsupported, name) {
					unsupported = append(unsupported, name)
				}
			}
		}
	}
	notFound := Result{Company: c, Unsupported: unsupported}
	if f.LinksOnly {
		if unsure {
			return notFound, Unsure
		}
		return notFound, NotFound
	}
	for _, slug := range Candidates(c.Name, c.Website) {
		for _, ats := range Order {
			if ctx.Err() != nil {
				return Result{}, Unsure
			}
			if try(ats, slug, ViaGuess) {
				return res, Found
			}
		}
	}
	if unsure {
		return notFound, Unsure
	}
	return notFound, NotFound
}

// count returns how many jobs the ATS lists for slug. sure is false when the answer
// isn't a clear "no board": rate limits, server errors, timeouts.
func (f *Finder) count(ctx context.Context, company, ats, slug string) (n int, sure bool) {
	src, ok := f.Sources[ats]
	if !ok {
		return 0, true
	}
	if f.isPaused(ats) {
		return 0, false // not checked: the company goes on the retry list
	}
	if lim := f.Limits[ats]; lim != nil {
		if err := lim.Wait(ctx); err != nil {
			return 0, false
		}
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	list, err := src.Fetch(ctx, company, slug)
	if err != nil {
		if noBoard(err) {
			f.record(ats, true)
			return 0, true
		}
		if f.OnUnclear != nil {
			f.OnUnclear(ats, slug, err)
		}
		f.record(ats, false)
		return 0, false
	}
	f.record(ats, true)
	return len(list), true
}

// noBoard reports whether err clearly means "this company has no board here".
func noBoard(err error) bool {
	// ErrUnexpectedBody: an unknown subdomain that answers with a web page instead of the API.
	if errors.Is(err, sources.ErrBadSlug) || errors.Is(err, sources.ErrUnexpectedBody) {
		return true
	}
	var se *sources.StatusError
	if errors.As(err, &se) {
		switch se.Code {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusGone, http.StatusUnprocessableEntity:
			return true
		}
		return false // 429, 403, 5xx: the API didn't really answer
	}
	var dnsErr *net.DNSError // Recruitee: no such subdomain
	return errors.As(err, &dnsErr) && dnsErr.IsNotFound
}

// Host turns "https://www.Example.com/careers" or "example.com" into "example.com".
func Host(website string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(website))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "www.")
	if !hostRe.MatchString(s) {
		return "", false
	}
	return s, true
}

// Hit is an ATS link found on a page.
type Hit struct{ ATS, Slug string }

var linkPatterns = []struct {
	ats string
	re  *regexp.Regexp
	// build turns the submatches into a slug; nil means "the first group is the slug".
	build func(m []string) string
}{
	{"greenhouse", regexp.MustCompile(`(?i)(?:boards|job-boards)(?:\.eu)?\.greenhouse\.io/(?:embed/job_board(?:/js)?\?for=)?([A-Za-z0-9_-]+)`), nil},
	{"lever", regexp.MustCompile(`(?i)jobs\.lever\.co/([A-Za-z0-9_.-]+)`), nil},
	{"ashby", regexp.MustCompile(`(?i)jobs\.ashbyhq\.com/([A-Za-z0-9_.-]+)`), nil},
	{"workable", regexp.MustCompile(`(?i)apply\.workable\.com/([A-Za-z0-9_-]+)`), nil},
	{"recruitee", regexp.MustCompile(`(?i)//([a-z0-9-]+)\.recruitee\.com`), nil},
	{"smartrecruiters", regexp.MustCompile(`(?i)(?:jobs|careers)\.smartrecruiters\.com/([A-Za-z0-9_-]+)`), nil},
	{"breezy", regexp.MustCompile(`(?i)//([a-z0-9-]+)\.breezy\.hr`), nil},
	{"bamboohr", regexp.MustCompile(`(?i)//([a-z0-9-]+)\.bamboohr\.com`), nil},
	{"teamtailor", regexp.MustCompile(`(?i)//([a-z0-9-]+)\.teamtailor\.com`), nil},
	{"personio", regexp.MustCompile(`(?i)//([a-z0-9-]+)\.jobs\.personio\.(?:de|com)`), nil},
	// https://centific.wd1.myworkdayjobs.com/en-US/Centific_Global -> centific.wd1.Centific_Global
	{"workday", regexp.MustCompile(`(?i)//([a-z0-9-]+)\.(wd[0-9]{1,3})\.myworkdayjobs\.com/(?:[a-z]{2}-[a-z]{2}/)?([A-Za-z0-9_-]+)`),
		func(m []string) string {
			if strings.EqualFold(m[3], "wday") { // the API path, not a careers site
				return ""
			}
			return strings.ToLower(m[1]) + "." + strings.ToLower(m[2]) + "." + m[3]
		}},
	// https://recruiting2.ultipro.com/SOR1001SORE/JobBoard/1fe5e40e-... -> recruiting2.SOR1001SORE.1fe5e40e-...
	{"ukg", regexp.MustCompile(`(?i)//(recruiting2?)\.ultipro\.com/([A-Za-z0-9]{3,30})/JobBoard/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`),
		func(m []string) string { return strings.ToLower(m[1]) + "." + m[2] + "." + strings.ToLower(m[3]) }},
}

// Careers systems we can't read yet. Only their names are reported (not slugs): adding
// one is a new source, decided by how many companies use it.
var unsupportedPatterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"icims", regexp.MustCompile(`(?i)[a-z0-9-]+\.icims\.com`)},
	{"jobvite", regexp.MustCompile(`(?i)jobs\.jobvite\.com/`)},
	{"taleo", regexp.MustCompile(`(?i)[a-z0-9-]+\.taleo\.net`)},
	{"successfactors", regexp.MustCompile(`(?i)(?:successfactors\.(?:com|eu)|jobs\.sap\.com|career[0-9]*\.sapsf\.)`)},
	{"oracle", regexp.MustCompile(`(?i)\.oraclecloud\.com/hcmUI`)},
	{"dayforce", regexp.MustCompile(`(?i)dayforcehcm\.com`)},
	{"jazzhr", regexp.MustCompile(`(?i)[a-z0-9-]+\.applytojob\.com`)},
	{"rippling", regexp.MustCompile(`(?i)ats\.rippling\.com`)},
	{"pinpoint", regexp.MustCompile(`(?i)[a-z0-9-]+\.pinpointhq\.com`)},
	{"comeet", regexp.MustCompile(`(?i)comeet\.(?:co|com)/jobs`)},
	{"zoho", regexp.MustCompile(`(?i)zohorecruit\.(?:com|eu|in)`)},
	{"paylocity", regexp.MustCompile(`(?i)recruiting\.paylocity\.com`)},
	{"adp", regexp.MustCompile(`(?i)workforcenow\.adp\.com`)},
	{"jobylon", regexp.MustCompile(`(?i)jobylon\.com`)},
	{"softgarden", regexp.MustCompile(`(?i)softgarden\.io`)},
	{"dvinci", regexp.MustCompile(`(?i)dvinci-hr\.com`)},
	{"join", regexp.MustCompile(`(?i)join\.com/companies/`)},
	{"homerun", regexp.MustCompile(`(?i)[a-z0-9-]+\.homerun\.co`)},
	{"freshteam", regexp.MustCompile(`(?i)[a-z0-9-]+\.freshteam\.com`)},
	{"manatal", regexp.MustCompile(`(?i)careers-page\.com`)},
	{"eightfold", regexp.MustCompile(`(?i)\.eightfold\.ai/careers`)},
	{"hibob", regexp.MustCompile(`(?i)[a-z0-9-]+\.careers\.hibob\.com`)},
	{"jobscore", regexp.MustCompile(`(?i)careers\.jobscore\.com`)},
	{"clearcompany", regexp.MustCompile(`(?i)clearcompany\.com/careers`)},
	{"applicantpro", regexp.MustCompile(`(?i)[a-z0-9-]+\.applicantpro\.com`)},
}

// FindUnsupported names the careers systems a page links to that we can't read yet.
func FindUnsupported(page string) []string {
	var out []string
	for _, p := range unsupportedPatterns {
		if p.re.MatchString(page) {
			out = append(out, p.name)
		}
	}
	return out
}

// Path parts that appear right after an ATS host but are not company slugs.
var notSlugs = map[string]bool{"embed": true, "api": true, "www": true, "wday": true, "app": true, "jobs": true,
	"careers": true, "js": true, "v1": true, "widget": true, "static": true, "assets": true, "cdn": true, "j": true}

// FindLinks returns every ATS board linked from a page, in order of appearance per ATS.
func FindLinks(page string) []Hit {
	var out []Hit
	for _, p := range linkPatterns {
		for _, m := range p.re.FindAllStringSubmatch(page, -1) {
			slug := strings.Trim(m[1], ".")
			if p.build != nil {
				slug = p.build(m)
			}
			h := Hit{ATS: p.ats, Slug: slug}
			if slug == "" || notSlugs[strings.ToLower(slug)] || slices.Contains(out, h) {
				continue
			}
			out = append(out, h)
		}
	}
	return out
}

// Trailing words that companies often drop from their ATS slug.
var suffixWords = map[string]bool{"group": true, "global": true, "international": true, "worldwide": true,
	"services": true, "service": true, "solutions": true, "inc": true, "llc": true, "ltd": true, "gmbh": true,
	"co": true, "corp": true, "corporation": true, "limited": true, "language": true, "languages": true,
	"translation": true, "translations": true, "interpreting": true, "interpreters": true}

// A slug made only of these words would match unrelated companies.
var tooGeneric = map[string]bool{"language": true, "languages": true, "translation": true,
	"translations": true, "global": true, "international": true, "services": true}

var parens = regexp.MustCompile(`\([^)]*\)`)

var accents = strings.NewReplacer("å", "a", "ä", "a", "à", "a", "á", "a", "â", "a", "ö", "o", "ø", "o",
	"ó", "o", "ô", "o", "é", "e", "è", "e", "ê", "e", "ë", "e", "ü", "u", "ú", "u", "í", "i", "ñ", "n",
	"ç", "c", "ß", "ss")

// Candidates returns slug guesses for a company, most likely first:
// "Propio Language Services" -> propiolanguageservices, propio-language-services, propio, ...
func Candidates(name, website string) []string {
	n := accents.Replace(strings.ToLower(parens.ReplaceAllString(name, " ")))
	words := strings.FieldsFunc(n, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })

	var out []string
	add := func(s string) {
		if len(s) >= 2 && len(s) <= 63 && !tooGeneric[s] && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	add(strings.Join(words, ""))
	add(strings.Join(words, "-"))

	core := words
	for len(core) > 1 && suffixWords[core[len(core)-1]] {
		core = core[:len(core)-1]
	}
	if len(core) < len(words) {
		add(strings.Join(core, ""))
		add(strings.Join(core, "-"))
	}
	if host, ok := Host(website); ok {
		add(strings.SplitN(host, ".", 2)[0])
	}
	return out
}

// BoardURL is the public jobs page for a board, for a person to check a result.
func BoardURL(ats, slug string) string {
	switch ats {
	case "greenhouse":
		return "https://boards.greenhouse.io/" + slug
	case "lever":
		return "https://jobs.lever.co/" + slug
	case "ashby":
		return "https://jobs.ashbyhq.com/" + slug
	case "workable":
		return "https://apply.workable.com/" + slug
	case "recruitee":
		return "https://" + strings.ToLower(slug) + ".recruitee.com"
	case "smartrecruiters":
		return "https://jobs.smartrecruiters.com/" + slug
	case "breezy":
		return "https://" + strings.ToLower(slug) + ".breezy.hr"
	case "bamboohr":
		return "https://" + strings.ToLower(slug) + ".bamboohr.com/careers"
	case "teamtailor":
		return "https://" + strings.ToLower(slug) + ".teamtailor.com/jobs"
	case "personio":
		return "https://" + strings.ToLower(slug) + ".jobs.personio.de"
	case "workday":
		if p := strings.SplitN(slug, ".", 3); len(p) == 3 {
			return "https://" + p[0] + "." + p[1] + ".myworkdayjobs.com/" + p[2]
		}
	case "ukg":
		if p := strings.SplitN(slug, ".", 3); len(p) == 3 {
			return "https://" + p[0] + ".ultipro.com/" + p[1] + "/JobBoard/" + p[2]
		}
	}
	return ""
}
