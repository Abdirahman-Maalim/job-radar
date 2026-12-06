package sources

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

type Greenhouse struct {
	Client  *Client
	BaseURL string // empty means the real API; tests point it at a fake server
}

func (g Greenhouse) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	if !slugRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	base := g.BaseURL
	if base == "" {
		base = "https://boards-api.greenhouse.io"
	}
	var body struct {
		Jobs []struct {
			ID          int64  `json:"id"`
			Title       string `json:"title"`
			AbsoluteURL string `json:"absolute_url"`
			UpdatedAt   string `json:"updated_at"`
			Content     string `json:"content"`
			Location    struct {
				Name string `json:"name"`
			} `json:"location"`
		} `json:"jobs"`
	}
	u := base + "/v1/boards/" + url.PathEscape(slug) + "/jobs?content=true"
	if err := g.Client.GetJSON(ctx, u, &body); err != nil {
		return nil, fmt.Errorf("greenhouse %s: %w", slug, err)
	}

	out := make([]jobs.Job, 0, len(body.Jobs))
	for _, j := range body.Jobs {
		job := jobs.Job{
			Source:      "greenhouse",
			ExternalID:  strconv.FormatInt(j.ID, 10),
			CompanyName: company,
			URL:         j.AbsoluteURL,
			Title:       j.Title,
			Location:    j.Location.Name,
			// Greenhouse sends HTML-escaped HTML, so unescape it first, then strip the tags.
			Description: jobs.HTMLToText(html.UnescapeString(j.Content)),
		}
		if t, err := time.Parse(time.RFC3339, j.UpdatedAt); err == nil {
			job.PostedAt = &t
		}
		out = append(out, job)
	}
	return out, nil
}
