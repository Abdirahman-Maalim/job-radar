package sources

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

const (
	ukgPageSize = 50
	ukgMaxPages = 40 // 2,000 jobs
)

// ukgSlugRe is "host.TENANT.boardId", e.g. "recruiting2.SOR1001SORE.1fe5e40e-4e0c-...".
// The host part may only be recruiting or recruiting2, so a slug can never point a
// request anywhere but *.ultipro.com.
var ukgSlugRe = regexp.MustCompile(`^(recruiting2?)\.([A-Za-z0-9]{3,30})\.([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)

// UKG reads the JSON search behind a UKG (UltiPro) job board:
// POST https://{host}.ultipro.com/{TENANT}/JobBoard/{board}/JobBoardView/LoadSearchResults.
// Only a short summary per job, so these are classified mostly from the title.
type UKG struct {
	Client  *Client
	BaseURL string // tests only: replaces the whole https://{host}.ultipro.com part
}

func (u UKG) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	m := ukgSlugRe.FindStringSubmatch(slug)
	if m == nil {
		return nil, ErrBadSlug
	}
	host := "https://" + m[1] + ".ultipro.com"
	board := "/" + m[2] + "/JobBoard/" + strings.ToLower(m[3])
	base := u.BaseURL
	if base == "" {
		base = host
	}

	var out []jobs.Job
	for page := 0; page < ukgMaxPages; page++ {
		var body struct {
			TotalCount    int `json:"totalCount"`
			Opportunities []struct {
				ID               string `json:"Id"`
				Title            string `json:"Title"`
				PostedDate       string `json:"PostedDate"`
				BriefDescription string `json:"BriefDescription"`
				Locations        []struct {
					LocalizedName string `json:"LocalizedName"`
					Address       struct {
						City  string `json:"City"`
						State struct {
							Code string `json:"Code"`
						} `json:"State"`
						Country struct {
							Code string `json:"Code"`
						} `json:"Country"`
					} `json:"Address"`
				} `json:"Locations"`
			} `json:"opportunities"`
		}
		req := map[string]any{
			"opportunitySearch": map[string]any{
				"Top": ukgPageSize, "Skip": page * ukgPageSize, "QueryString": "",
				"OrderBy": []map[string]any{{"Value": "postedDateDesc", "PropertyName": "PostedDate", "Ascending": false}},
				"Filters": []any{},
			},
		}
		if err := u.Client.PostJSON(ctx, base+board+"/JobBoardView/LoadSearchResults", req, &body); err != nil {
			return nil, fmt.Errorf("ukg %s: %w", m[2], err)
		}
		for _, o := range body.Opportunities {
			if o.ID == "" {
				continue
			}
			var places []string
			for _, l := range o.Locations {
				place := joinNonEmpty(", ", l.Address.City, l.Address.State.Code, l.Address.Country.Code)
				if place == "" {
					place = l.LocalizedName
				}
				places = append(places, place)
			}
			loc := joinNonEmpty("; ", places...)
			mode := "unknown"
			if strings.Contains(strings.ToLower(o.Title+" "+loc), "remote") {
				mode = "remote"
			}
			out = append(out, jobs.Job{
				Source:      "ukg",
				ExternalID:  o.ID, // a UUID, unique across tenants
				CompanyName: company,
				URL:         host + board + "/OpportunityDetail?opportunityId=" + url.QueryEscape(o.ID),
				Title:       o.Title,
				Location:    loc,
				Description: jobs.HTMLToText(o.BriefDescription),
				WorkMode:    mode,
				PostedAt:    parseTime(o.PostedDate, time.RFC3339Nano, "2006-01-02T15:04:05"),
			})
		}
		if len(body.Opportunities) < ukgPageSize || len(out) >= body.TotalCount {
			return out, nil
		}
	}
	// A partial list would make the scanner close every job past the cap.
	return nil, fmt.Errorf("ukg %s: more than %d postings", m[2], ukgMaxPages*ukgPageSize)
}
