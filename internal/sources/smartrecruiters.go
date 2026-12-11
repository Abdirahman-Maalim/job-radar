package sources

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

const (
	srPageSize = 100 // the API's maximum
	srMaxPages = 30  // 3,000 jobs: a cap on how much one company can make us fetch
)

// SmartRecruiters reads the public Posting API, one page of 100 at a time.
// The list has no descriptions (that would cost one extra request per job), so these
// jobs are classified from the title and location only.
type SmartRecruiters struct {
	Client  *Client
	BaseURL string
}

func (s SmartRecruiters) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	if !slugRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	base := s.BaseURL
	if base == "" {
		base = "https://api.smartrecruiters.com"
	}

	var out []jobs.Job
	for page := 0; page < srMaxPages; page++ {
		var body struct {
			TotalFound int `json:"totalFound"`
			Content    []struct {
				ID               string `json:"id"`
				Name             string `json:"name"`
				ReleasedDate     string `json:"releasedDate"`
				TypeOfEmployment struct {
					Label string `json:"label"` // "Full-time", "Part-time", "Contractor"
				} `json:"typeOfEmployment"`
				Location struct {
					City    string `json:"city"`
					Region  string `json:"region"`
					Country string `json:"country"`
					Remote  bool   `json:"remote"`
					Hybrid  bool   `json:"hybrid"`
				} `json:"location"`
			} `json:"content"`
		}
		u := base + "/v1/companies/" + url.PathEscape(slug) + "/postings?limit=" +
			strconv.Itoa(srPageSize) + "&offset=" + strconv.Itoa(page*srPageSize)
		if err := s.Client.GetJSON(ctx, u, &body); err != nil {
			return nil, fmt.Errorf("smartrecruiters %s: %w", slug, err)
		}
		for _, p := range body.Content {
			out = append(out, jobs.Job{
				Source:         "smartrecruiters",
				ExternalID:     p.ID,
				CompanyName:    company,
				URL:            "https://jobs.smartrecruiters.com/" + url.PathEscape(slug) + "/" + url.PathEscape(p.ID),
				Title:          p.Name,
				Location:       joinNonEmpty(", ", p.Location.City, p.Location.Region, p.Location.Country),
				WorkMode:       modeFromFlags(p.Location.Remote, p.Location.Hybrid, false),
				EmploymentType: p.TypeOfEmployment.Label,
				PostedAt:       parseTime(p.ReleasedDate, time.RFC3339Nano),
			})
		}
		if len(body.Content) < srPageSize || len(out) >= body.TotalFound {
			return out, nil
		}
	}
	// A partial list would make the scanner close every job past the cap, so refuse it:
	// the scanner then keeps this company's existing jobs open.
	return nil, fmt.Errorf("smartrecruiters %s: more than %d postings", slug, srMaxPages*srPageSize)
}
