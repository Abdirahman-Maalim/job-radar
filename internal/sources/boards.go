package sources

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// Job boards search many employers at once. Each board-and-country pair is one row in
// companies (ats "jooble", slug "us"); the jobs carry the real employer's name.
//
// Their free plans allow only a small number of requests a day, so every board says how
// often it may be scanned, and a scan makes one request per search word.

// ErrNotConfigured means there is no API key for this board or country: skipped quietly.
var ErrNotConfigured = errors.New("no API key for this board and country")

// Board is a Source with a daily request budget.
type Board interface {
	Source
	Every() time.Duration
}

// BoardQueries are the searches every board scan runs: one request each.
var BoardQueries = []string{"interpreter", "translator", "transcription", "localization"}

// localQueries are added in countries where most ads are in another language: an English
// search on Jooble Germany misses "Dolmetscher". The classifier knows these words too.
var localQueries = map[string][]string{
	"de": {"Dolmetscher", "Übersetzer"},
	"at": {"Dolmetscher", "Übersetzer"},
	"ch": {"Dolmetscher", "Übersetzer"},
	"fr": {"interprète", "traducteur"},
	"be": {"tolk", "interprète"},
	"nl": {"tolk", "vertaler"},
	"es": {"intérprete", "traductor"},
	"it": {"interprete", "traduttore"},
	"pt": {"intérprete", "tradutor"},
	"se": {"tolk", "översättare"},
	"pl": {"tłumacz"},
}

// queriesFor is the searches for one country: the English ones, then its own words.
func queriesFor(country string) []string {
	return append(append([]string{}, BoardQueries...), localQueries[country]...)
}

var (
	countrySlugRe = regexp.MustCompile(`^[a-z]{2}$`)
	joobleKeyRe   = regexp.MustCompile(`^[A-Za-z0-9-]{8,100}$`)
	adzunaIDRe    = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)
	adzunaKeyRe   = regexp.MustCompile(`^[A-Za-z0-9]{1,128}$`)
	idRe          = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
)

// ParseJoobleKeys reads JOOBLE_KEYS, "us:KEY,gb:KEY": Jooble issues one key per country.
func ParseJoobleKeys(v string) (map[string]string, error) {
	keys := map[string]string{}
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		cc, key, ok := strings.Cut(part, ":")
		cc = strings.ToLower(strings.TrimSpace(cc))
		key = strings.TrimSpace(key)
		if !ok || !countrySlugRe.MatchString(cc) || !joobleKeyRe.MatchString(key) {
			return nil, errors.New(`JOOBLE_KEYS must look like "us:KEY,gb:KEY" (two-letter country, then the key)`)
		}
		keys[cc] = key
	}
	return keys, nil
}

// ValidAdzunaCredentials checks ADZUNA_APP_ID and ADZUNA_APP_KEY.
func ValidAdzunaCredentials(id, key string) bool {
	return adzunaIDRe.MatchString(id) && adzunaKeyRe.MatchString(key)
}

// ---- Jooble ----

type Jooble struct {
	Client   *Client
	Keys     map[string]string // country -> key
	Interval time.Duration
	BaseURL  string // empty means the country's real site; tests point it at a fake server}
}

func (b Jooble) Every() time.Duration { return b.Interval }

// joobleSite is a country's own Jooble site. Each has its own database, and a key works
// only on the site that issued it.
func joobleSite(country string) string {
	switch country {
	case "us":
		return "https://jooble.org"
	case "gb":
		return "https://uk.jooble.org"
	}
	return "https://" + country + ".jooble.org"
}

func (b Jooble) Fetch(ctx context.Context, _, country string) ([]jobs.Job, error) {
	if !countrySlugRe.MatchString(country) {
		return nil, ErrBadSlug
	}
	key, ok := b.Keys[country]
	if !ok {
		return nil, ErrNotConfigured
	}
	base := b.BaseURL
	if base == "" {
		base = joobleSite(country)
	}
	byID := map[string]jobs.Job{}
	var order []string
	for _, q := range queriesFor(country) {
		var body struct {
			Jobs []struct {
				ID       json64 `json:"id"`
				Title    string `json:"title"`
				Location string `json:"location"`
				Snippet  string `json:"snippet"`
				Type     string `json:"type"`
				Link     string `json:"link"`
				Company  string `json:"company"`
				Updated  string `json:"updated"`
			} `json:"jobs"`
		}
		req := map[string]any{"keywords": q, "location": "", "page": 1, "ResultOnPage": 50}
		// The key is in the path; the client keeps URLs out of its errors.
		if err := b.Client.PostJSON(ctx, base+"/api/"+url.PathEscape(key), req, &body); err != nil {
			return nil, fmt.Errorf("jooble %s %q: %w", country, q, err)
		}
		for _, j := range body.Jobs {
			id := string(j.ID)
			if id == "" || j.Company == "" {
				continue
			}
			if _, seen := byID[id]; seen {
				continue
			}
			job := jobs.Job{
				Source:         "jooble",
				ExternalID:     country + ":" + id, // each country numbers its jobs separately
				CompanyName:    j.Company,
				URL:            j.Link, // never changed: Jooble counts clicks by it
				Title:          jobs.HTMLToText(j.Title),
				Location:       j.Location,
				Description:    jobs.HTMLToText(j.Snippet),
				EmploymentType: j.Type,
				// Jooble sends local times without a zone; UTC is close enough for "posted N days ago".
				PostedAt: parseTime(j.Updated, "2006-01-02T15:04:05.9999999", "2006-01-02T15:04:05"),
			}
			byID[id] = job
			order = append(order, id)
		}
	}
	out := make([]jobs.Job, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out, nil
}

// json64 accepts an id sent as a number or a string.
type json64 string

func (v *json64) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if _, err := strconv.ParseInt(s, 10, 64); err != nil && !idRe.MatchString(s) {
		return fmt.Errorf("unexpected id %q", s)
	}
	*v = json64(s)
	return nil
}

// ---- Adzuna ----

type Adzuna struct {
	Client   *Client
	AppID    string
	AppKey   string
	Interval time.Duration
	BaseURL  string
}

func (b Adzuna) Every() time.Duration { return b.Interval }

func (b Adzuna) Fetch(ctx context.Context, _, country string) ([]jobs.Job, error) {
	if !countrySlugRe.MatchString(country) {
		return nil, ErrBadSlug
	}
	if b.AppID == "" || b.AppKey == "" {
		return nil, ErrNotConfigured
	}
	base := b.BaseURL
	if base == "" {
		base = "https://api.adzuna.com"
	}
	byID := map[string]jobs.Job{}
	var order []string
	for _, q := range queriesFor(country) {
		var body struct {
			Results []struct {
				ID          string `json:"id"`
				Title       string `json:"title"`
				Description string `json:"description"`
				RedirectURL string `json:"redirect_url"`
				Created     string `json:"created"`
				ContractTyp string `json:"contract_type"`
				ContractTim string `json:"contract_time"`
				Company     struct {
					DisplayName string `json:"display_name"`
				} `json:"company"`
				Location struct {
					DisplayName string   `json:"display_name"`
					Area        []string `json:"area"`
				} `json:"location"`
			} `json:"results"`
		}
		v := url.Values{}
		v.Set("app_id", b.AppID)
		v.Set("app_key", b.AppKey)
		v.Set("what", q)
		v.Set("results_per_page", "50")
		v.Set("max_days_old", "30")
		v.Set("content-type", "application/json")
		u := base + "/v1/api/jobs/" + country + "/search/1?" + v.Encode()
		if err := b.Client.GetJSON(ctx, u, &body); err != nil {
			return nil, fmt.Errorf("adzuna %s %q: %w", country, q, err)
		}
		for _, j := range body.Results {
			if j.ID == "" || j.Company.DisplayName == "" {
				continue
			}
			if _, seen := byID[j.ID]; seen {
				continue
			}
			loc := j.Location.DisplayName
			// "London" alone doesn't name the country; area runs from country to town, e.g. ["UK", "London"].
			if len(j.Location.Area) > 0 && !strings.Contains(loc, j.Location.Area[0]) {
				loc = joinNonEmpty(", ", loc, j.Location.Area[0])
			}
			byID[j.ID] = jobs.Job{
				Source:         "adzuna",
				ExternalID:     j.ID,
				CompanyName:    j.Company.DisplayName,
				URL:            j.RedirectURL,
				Title:          jobs.HTMLToText(j.Title),
				Location:       loc,
				Description:    jobs.HTMLToText(j.Description),
				EmploymentType: adzunaEmployment(j.ContractTim, j.ContractTyp),
				PostedAt:       parseTime(j.Created, time.RFC3339),
			}
			order = append(order, j.ID)
		}
	}
	out := make([]jobs.Job, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out, nil
}

// adzunaEmployment turns contract_time/contract_type ("full_time", "contract") into the
// wording the work-type classifier reads.
func adzunaEmployment(contractTime, contractType string) string {
	words := map[string]string{"full_time": "Full-Time", "part_time": "Part-Time", "contract": "Contract", "permanent": "Permanent"}
	return joinNonEmpty(" ", words[contractTime], words[contractType])
}
