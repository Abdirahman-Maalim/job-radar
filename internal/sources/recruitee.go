package sources

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// Recruitee reads the public Careers Site API, which lives on the company's own
// subdomain: https://{slug}.recruitee.com/api/offers/
type Recruitee struct {
	Client  *Client
	BaseURL string // tests only: replaces the whole https://{slug}.recruitee.com part
}

func (r Recruitee) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	// The slug becomes part of the hostname, so it must be a single DNS label.
	if !hostLabelRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	base := r.BaseURL
	if base == "" {
		base = "https://" + strings.ToLower(slug) + ".recruitee.com"
	}
	var body struct {
		Offers []struct {
			ID             int64  `json:"id"`
			Title          string `json:"title"`
			Status         string `json:"status"`
			CareersURL     string `json:"careers_url"`
			Location       string `json:"location"`
			City           string `json:"city"`
			Country        string `json:"country"`
			Remote         bool   `json:"remote"`
			Hybrid         bool   `json:"hybrid"`
			OnSite         bool   `json:"on_site"`
			PublishedAt    string `json:"published_at"`
			EmploymentType string `json:"employment_type_code"` // "fulltime_permanent", "parttime", "freelance"
			Description    string `json:"description"`          // HTML
			Requirements   string `json:"requirements"`         // HTML
		} `json:"offers"`
	}
	if err := r.Client.GetJSON(ctx, base+"/api/offers/", &body); err != nil {
		return nil, fmt.Errorf("recruitee %s: %w", slug, err)
	}

	out := make([]jobs.Job, 0, len(body.Offers))
	for _, o := range body.Offers {
		if o.Status != "" && o.Status != "published" {
			continue
		}
		loc := o.Location
		if loc == "" {
			loc = joinNonEmpty(", ", o.City, o.Country)
		}
		out = append(out, jobs.Job{
			Source:         "recruitee",
			ExternalID:     strconv.FormatInt(o.ID, 10),
			CompanyName:    company,
			URL:            o.CareersURL,
			Title:          o.Title,
			Location:       loc,
			Description:    strings.TrimSpace(jobs.HTMLToText(o.Description) + " " + jobs.HTMLToText(o.Requirements)),
			WorkMode:       modeFromFlags(o.Remote, o.Hybrid, o.OnSite),
			EmploymentType: o.EmploymentType,
			// Recruitee has used both formats over time.
			PostedAt: parseTime(o.PublishedAt, time.RFC3339, "2006-01-02 15:04:05 MST"),
		})
	}
	return out, nil
}
