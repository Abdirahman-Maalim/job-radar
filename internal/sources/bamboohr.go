package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// BambooHR reads the public careers list on the company's own subdomain:
// https://{slug}.bamboohr.com/careers/list. The list has no descriptions, so these jobs
// are classified from the title and location only.
type BambooHR struct {
	Client  *Client
	BaseURL string // tests only: replaces the whole https://{slug}.bamboohr.com part
}

func (b BambooHR) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	// The slug becomes part of the hostname, so it must be a single DNS label.
	if !hostLabelRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	host := "https://" + strings.ToLower(slug) + ".bamboohr.com"
	base := b.BaseURL
	if base == "" {
		base = host
	}
	var body struct {
		Result []struct {
			ID             flexString `json:"id"`
			JobOpeningName string     `json:"jobOpeningName"`
			Location       struct {
				City  string `json:"city"`
				State string `json:"state"`
			} `json:"location"`
			ATSLocation struct {
				Country string `json:"country"`
			} `json:"atsLocation"`
			IsRemote     *bool      `json:"isRemote"`
			LocationType flexString `json:"locationType"` // "1" = remote
		} `json:"result"`
	}
	if err := b.Client.GetJSON(ctx, base+"/careers/list", &body); err != nil {
		return nil, fmt.Errorf("bamboohr %s: %w", slug, err)
	}

	out := make([]jobs.Job, 0, len(body.Result))
	for _, j := range body.Result {
		if j.ID == "" {
			continue
		}
		remote := (j.IsRemote != nil && *j.IsRemote) || j.LocationType == "1"
		mode := "unknown" // no clear on-site or hybrid flag in the list
		if remote {
			mode = "remote"
		}
		out = append(out, jobs.Job{
			Source: "bamboohr",
			// BambooHR ids are small per-company numbers ("41"), so two companies share
			// them; the slug prefix keeps (source, external_id) unique across companies.
			ExternalID:  strings.ToLower(slug) + ":" + string(j.ID),
			CompanyName: company,
			// Links always point at the real host, never at BaseURL.
			URL:      host + "/careers/" + string(j.ID),
			Title:    j.JobOpeningName,
			Location: joinNonEmpty(", ", j.Location.City, j.Location.State, j.ATSLocation.Country),
			WorkMode: mode,
		})
	}
	return out, nil
}

// flexString accepts a JSON string or number (BambooHR sends ids as either) and keeps
// it as text; null becomes "".
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		*f = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexString(n.String())
	return nil
}
