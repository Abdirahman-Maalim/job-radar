package sources

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// Workable reads the public widget API behind Workable-hosted careers pages.
// details=true adds each job's description in the same response.
type Workable struct {
	Client  *Client
	BaseURL string
}

func (w Workable) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	if !slugRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	base := w.BaseURL
	if base == "" {
		base = "https://apply.workable.com"
	}
	var body struct {
		Jobs []struct {
			Shortcode     string `json:"shortcode"`
			Title         string `json:"title"`
			URL           string `json:"url"`
			Shortlink     string `json:"shortlink"`
			Telecommuting bool   `json:"telecommuting"`
			PublishedOn   string `json:"published_on"` // 2026-12-01
			City          string `json:"city"`
			State         string `json:"state"`
			Country       string `json:"country"`
			Description   string `json:"description"` // HTML
		} `json:"jobs"`
	}
	u := base + "/api/v1/widget/accounts/" + url.PathEscape(slug) + "?details=true"
	if err := w.Client.GetJSON(ctx, u, &body); err != nil {
		return nil, fmt.Errorf("workable %s: %w", slug, err)
	}

	out := make([]jobs.Job, 0, len(body.Jobs))
	for _, j := range body.Jobs {
		link := j.URL
		if link == "" {
			link = j.Shortlink
		}
		mode := "unknown" // Workable only says "remote or not", so false is not proof of on-site
		if j.Telecommuting {
			mode = "remote"
		}
		out = append(out, jobs.Job{
			Source:      "workable",
			ExternalID:  j.Shortcode,
			CompanyName: company,
			URL:         link,
			Title:       j.Title,
			Location:    joinNonEmpty(", ", j.City, j.State, j.Country),
			Description: jobs.HTMLToText(j.Description),
			WorkMode:    mode,
			PostedAt:    parseTime(j.PublishedOn, time.DateOnly, time.RFC3339),
		})
	}
	return out, nil
}
