package sources

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// Breezy reads the public JSON feed on the company's own subdomain:
// https://{slug}.breezy.hr/json. It has no descriptions, so these jobs are classified
// from the title and location only.
type Breezy struct {
	Client  *Client
	BaseURL string // tests only: replaces the whole https://{slug}.breezy.hr part
}

func (b Breezy) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	// The slug becomes part of the hostname, so it must be a single DNS label.
	if !hostLabelRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	host := "https://" + strings.ToLower(slug) + ".breezy.hr"
	base := b.BaseURL
	if base == "" {
		base = host
	}
	var list []struct {
		ID            string `json:"id"`
		FriendlyID    string `json:"friendly_id"`
		Name          string `json:"name"`
		URL           string `json:"url"`
		PublishedDate string `json:"published_date"`
		Type          struct {
			Name string `json:"name"` // "Full-Time", "Contract", "Part-Time"
		} `json:"type"`
		Location struct {
			Name     string `json:"name"`
			City     string `json:"city"`
			IsRemote bool   `json:"is_remote"`
			Country  struct {
				Name string `json:"name"`
			} `json:"country"`
		} `json:"location"`
	}
	if err := b.Client.GetJSON(ctx, base+"/json", &list); err != nil {
		return nil, fmt.Errorf("breezy %s: %w", slug, err)
	}

	out := make([]jobs.Job, 0, len(list))
	for _, j := range list {
		if j.ID == "" {
			continue
		}
		link := j.URL
		if link == "" && j.FriendlyID != "" {
			link = host + "/p/" + j.FriendlyID
		}
		loc := j.Location.Name
		if loc == "" {
			loc = joinNonEmpty(", ", j.Location.City, j.Location.Country.Name)
		}
		mode := "unknown"
		if j.Location.IsRemote {
			mode = "remote"
		}
		out = append(out, jobs.Job{
			Source:         "breezy",
			ExternalID:     j.ID,
			CompanyName:    company,
			URL:            link,
			Title:          j.Name,
			Location:       loc,
			WorkMode:       mode,
			EmploymentType: j.Type.Name,
			PostedAt:       parseTime(j.PublishedDate, time.RFC3339Nano),
		})
	}
	return out, nil
}
