package sources

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

const (
	wdPageSize = 20  // Workday's maximum
	wdMaxPages = 100 // 2,000 jobs
)

// workdaySlugRe is "tenant.wdN.site", e.g. "centific.wd1.Centific_Global". Only the
// tenant and the wdN data-centre code go into the hostname, and both are checked here,
// so a slug can never point a request anywhere but *.myworkdayjobs.com.
var workdaySlugRe = regexp.MustCompile(`^([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)\.(wd[0-9]{1,3})\.([A-Za-z0-9_-]{1,100})$`)

// Workday reads the JSON search behind a company's Workday careers site:
// POST https://{tenant}.{wdN}.myworkdayjobs.com/wday/cxs/{tenant}/{site}/jobs.
// The list has no descriptions (one more request per job), so these jobs are
// classified from the title and location only.
type Workday struct {
	Client  *Client
	BaseURL string // tests only: replaces the whole https://{tenant}.{wdN}.myworkdayjobs.com part
}

func (w Workday) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	m := workdaySlugRe.FindStringSubmatch(slug)
	if m == nil {
		return nil, ErrBadSlug
	}
	tenant, dc, site := m[1], m[2], m[3]
	host := "https://" + tenant + "." + dc + ".myworkdayjobs.com"
	base := w.BaseURL
	if base == "" {
		base = host
	}
	endpoint := base + "/wday/cxs/" + tenant + "/" + site + "/jobs"

	var out []jobs.Job
	total := -1
	for page := 0; page < wdMaxPages; page++ {
		var body struct {
			Total       int `json:"total"`
			JobPostings []struct {
				Title         string   `json:"title"`
				ExternalPath  string   `json:"externalPath"` // /job/City/Title_R123
				LocationsText string   `json:"locationsText"`
				RemoteType    string   `json:"remoteType"`
				BulletFields  []string `json:"bulletFields"` // [0] is usually the requisition id
				PostedOn      string   `json:"postedOn"`     // "Posted Today", "Posted 3 Days Ago", "Posted 30+ Days Ago"
			} `json:"jobPostings"`
		}
		req := map[string]any{"appliedFacets": map[string]any{}, "limit": wdPageSize,
			"offset": page * wdPageSize, "searchText": ""}
		if err := w.Client.PostJSON(ctx, endpoint, req, &body); err != nil {
			return nil, fmt.Errorf("workday %s: %w", slug, err)
		}
		// Workday reports the total on the first page only; later pages say 0.
		if total < 0 {
			total = body.Total
		}
		for _, p := range body.JobPostings {
			path := strings.TrimSpace(p.ExternalPath)
			if !strings.HasPrefix(path, "/job/") {
				continue
			}
			id := path
			if len(p.BulletFields) > 0 && strings.TrimSpace(p.BulletFields[0]) != "" {
				id = strings.TrimSpace(p.BulletFields[0])
			}
			out = append(out, jobs.Job{
				Source:      "workday",
				ExternalID:  tenant + ":" + id,
				CompanyName: company,
				URL:         host + "/" + site + path,
				Title:       p.Title,
				Location:    p.LocationsText,
				WorkMode:    workdayMode(p.RemoteType, p.LocationsText),
				PostedAt:    workdayPosted(p.PostedOn, time.Now()),
			})
		}
		if len(body.JobPostings) < wdPageSize || len(out) >= total {
			return out, nil
		}
	}
	// A partial list would make the scanner close every job past the cap.
	return nil, fmt.Errorf("workday %s: more than %d postings", slug, wdMaxPages*wdPageSize)
}

var wdDaysAgoRe = regexp.MustCompile(`(?i)(\d{1,3})\+?\s+days?\s+ago`)

// workdayPosted turns Workday's "Posted 3 Days Ago" into a date. "30+ Days Ago" gives
// 30 days ago, a lower bound; the store keeps the earliest date it has seen, so that
// doesn't creep forward on later scans.
func workdayPosted(s string, now time.Time) *time.Time {
	s = strings.ToLower(s)
	day := now.UTC().Truncate(24 * time.Hour)
	var t time.Time
	switch {
	case strings.Contains(s, "today"):
		t = day
	case strings.Contains(s, "yesterday"):
		t = day.AddDate(0, 0, -1)
	default:
		m := wdDaysAgoRe.FindStringSubmatch(s)
		if m == nil {
			return nil
		}
		n, _ := strconv.Atoi(m[1])
		t = day.AddDate(0, 0, -n)
	}
	return &t
}

func workdayMode(remoteType, locations string) string {
	r := strings.ToLower(remoteType)
	switch {
	case strings.Contains(r, "hybrid"):
		return "hybrid"
	case strings.Contains(r, "remote"):
		return "remote"
	case strings.Contains(r, "site") || strings.Contains(r, "office"):
		return "onsite"
	case strings.Contains(strings.ToLower(locations), "remote"):
		return "remote"
	}
	return "unknown"
}
