package sources

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// Personio reads the public XML feed on the company's own subdomain:
// https://{slug}.jobs.personio.de/xml?language=en. The feed has full descriptions.
type Personio struct {
	Client  *Client
	BaseURL string // tests only: replaces the whole https://{slug}.jobs.personio.de part
}

func (p Personio) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	// The slug becomes part of the hostname, so it must be a single DNS label.
	if !hostLabelRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	host := "https://" + strings.ToLower(slug) + ".jobs.personio.de"
	base := p.BaseURL
	if base == "" {
		base = host
	}
	// XMLName makes the root element required: a web page answered with 200 fails to
	// decode instead of looking like a feed with no jobs (which would close every job).
	var feed struct {
		XMLName   xml.Name `xml:"workzag-jobs"`
		Positions []struct {
			ID                string   `xml:"id"`
			Name              string   `xml:"name"`
			Office            string   `xml:"office"`
			AdditionalOffices []string `xml:"additionalOffices>office"`
			CreatedAt         string   `xml:"createdAt"`
			EmploymentType    string   `xml:"employmentType"` // permanent, temporary, freelance, intern
			Schedule          string   `xml:"schedule"`       // full-time, part-time
			Descriptions      []struct {
				Name  string `xml:"name"`
				Value string `xml:"value"` // HTML
			} `xml:"jobDescriptions>jobDescription"`
		} `xml:"position"`
	}
	if err := p.Client.GetXML(ctx, base+"/xml?language=en", &feed); err != nil {
		return nil, fmt.Errorf("personio %s: %w", slug, err)
	}

	out := make([]jobs.Job, 0, len(feed.Positions))
	for _, j := range feed.Positions {
		id := strings.TrimSpace(j.ID)
		if id == "" {
			continue
		}
		offices := append([]string{j.Office}, j.AdditionalOffices...)
		var desc strings.Builder
		for _, d := range j.Descriptions {
			desc.WriteString(jobs.HTMLToText(d.Name) + " " + jobs.HTMLToText(d.Value) + " ")
		}
		out = append(out, jobs.Job{
			Source:         "personio",
			ExternalID:     id,
			CompanyName:    company,
			URL:            host + "/job/" + id + "?language=en",
			Title:          j.Name,
			Location:       joinNonEmpty(", ", offices...),
			Description:    strings.TrimSpace(desc.String()),
			WorkMode:       officesMode(offices),
			EmploymentType: joinNonEmpty(" ", j.Schedule, j.EmploymentType),
			PostedAt:       parseTime(j.CreatedAt, time.RFC3339),
		})
	}
	return out, nil
}

// officesMode: Personio has no work-mode field; companies list "Remote" as an office.
func officesMode(offices []string) string {
	for _, o := range offices {
		if strings.Contains(strings.ToLower(o), "remote") {
			return "remote"
		}
	}
	return "unknown"
}
