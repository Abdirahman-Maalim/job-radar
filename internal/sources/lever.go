package sources

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

type Lever struct {
	Client  *Client
	BaseURL string
}

func (l Lever) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	if !slugRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	base := l.BaseURL
	if base == "" {
		base = "https://api.lever.co"
	}
	var body []struct {
		ID               string `json:"id"`
		Text             string `json:"text"`
		HostedURL        string `json:"hostedUrl"`
		CreatedAt        int64  `json:"createdAt"`
		WorkplaceType    string `json:"workplaceType"`
		DescriptionPlain string `json:"descriptionPlain"`
		AdditionalPlain  string `json:"additionalPlain"`
		Categories       struct {
			Location     string   `json:"location"`
			AllLocations []string `json:"allLocations"`
			Commitment   string   `json:"commitment"` // "Full-time", "Part-time", "Contract"
		} `json:"categories"`
	}
	u := base + "/v0/postings/" + url.PathEscape(slug) + "?mode=json"
	if err := l.Client.GetJSON(ctx, u, &body); err != nil {
		return nil, fmt.Errorf("lever %s: %w", slug, err)
	}

	out := make([]jobs.Job, 0, len(body))
	for _, j := range body {
		locs := j.Categories.AllLocations
		if len(locs) == 0 && j.Categories.Location != "" {
			locs = []string{j.Categories.Location}
		}
		job := jobs.Job{
			Source:         "lever",
			ExternalID:     j.ID,
			CompanyName:    company,
			URL:            j.HostedURL,
			Title:          j.Text,
			Location:       strings.Join(locs, ", "),
			Description:    strings.TrimSpace(j.DescriptionPlain + " " + j.AdditionalPlain),
			WorkMode:       leverWorkMode(j.WorkplaceType),
			EmploymentType: j.Categories.Commitment,
		}
		if j.CreatedAt > 0 {
			t := time.UnixMilli(j.CreatedAt).UTC()
			job.PostedAt = &t
		}
		out = append(out, job)
	}
	return out, nil
}

func leverWorkMode(s string) string {
	switch strings.ToLower(s) {
	case "remote":
		return "remote"
	case "hybrid":
		return "hybrid"
	case "on-site", "onsite":
		return "onsite"
	}
	return "unknown"
}
