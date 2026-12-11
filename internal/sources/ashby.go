package sources

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// Ashby reads the public job board API: one request returns every listed job.
type Ashby struct {
	Client  *Client
	BaseURL string
}

func (a Ashby) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	if !slugRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	base := a.BaseURL
	if base == "" {
		base = "https://api.ashbyhq.com"
	}
	var body struct {
		Jobs []struct {
			ID                 string `json:"id"`
			Title              string `json:"title"`
			Location           string `json:"location"`
			SecondaryLocations []struct {
				Location string `json:"location"`
			} `json:"secondaryLocations"`
			IsListed         bool   `json:"isListed"`
			WorkplaceType    string `json:"workplaceType"`  // OnSite, Remote or Hybrid
			EmploymentType   string `json:"employmentType"` // FullTime, PartTime, Contract, Temporary, Intern
			JobURL           string `json:"jobUrl"`
			PublishedAt      string `json:"publishedAt"`
			DescriptionPlain string `json:"descriptionPlain"`
		} `json:"jobs"`
	}
	u := base + "/posting-api/job-board/" + url.PathEscape(slug) + "?includeCompensation=false"
	if err := a.Client.GetJSON(ctx, u, &body); err != nil {
		return nil, fmt.Errorf("ashby %s: %w", slug, err)
	}

	out := make([]jobs.Job, 0, len(body.Jobs))
	for _, j := range body.Jobs {
		if !j.IsListed {
			continue // unlisted jobs are only reachable by direct link
		}
		locs := []string{j.Location}
		for _, s := range j.SecondaryLocations {
			locs = append(locs, s.Location)
		}
		out = append(out, jobs.Job{
			Source:         "ashby",
			ExternalID:     j.ID,
			CompanyName:    company,
			URL:            j.JobURL,
			Title:          j.Title,
			Location:       joinNonEmpty(", ", locs...),
			Description:    j.DescriptionPlain,
			WorkMode:       ashbyWorkMode(j.WorkplaceType),
			EmploymentType: j.EmploymentType,
			PostedAt:       parseTime(j.PublishedAt, time.RFC3339Nano),
		})
	}
	return out, nil
}

func ashbyWorkMode(s string) string {
	switch strings.ToLower(s) {
	case "remote":
		return "remote"
	case "hybrid":
		return "hybrid"
	case "onsite":
		return "onsite"
	}
	return "unknown"
}
