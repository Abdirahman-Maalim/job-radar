package sources

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// Teamtailor reads the public RSS feed of a company's career site:
// https://{slug}.teamtailor.com/jobs.rss. It has full descriptions, locations and a
// remote status.
type Teamtailor struct {
	Client  *Client
	BaseURL string // tests only: replaces the whole https://{slug}.teamtailor.com part
}

func (t Teamtailor) Fetch(ctx context.Context, company, slug string) ([]jobs.Job, error) {
	// The slug becomes part of the hostname, so it must be a single DNS label.
	if !hostLabelRe.MatchString(slug) {
		return nil, ErrBadSlug
	}
	base := t.BaseURL
	if base == "" {
		base = "https://" + strings.ToLower(slug) + ".teamtailor.com"
	}
	// XMLName makes <rss> required, so a web page can't pass as an empty feed. Tags are
	// matched by local name, so tt:locations and locations both work.
	var feed struct {
		XMLName xml.Name `xml:"rss"`
		Items   []struct {
			Title        string `xml:"title"`
			Link         string `xml:"link"`
			GUID         string `xml:"guid"`
			PubDate      string `xml:"pubDate"`
			Description  string `xml:"description"` // HTML
			RemoteStatus string `xml:"remoteStatus"`
			Locations    []struct {
				Name    string `xml:"name"`
				City    string `xml:"city"`
				Country string `xml:"country"`
			} `xml:"locations>location"`
		} `xml:"channel>item"`
	}
	if err := t.Client.GetXML(ctx, base+"/jobs.rss", &feed); err != nil {
		return nil, fmt.Errorf("teamtailor %s: %w", slug, err)
	}

	out := make([]jobs.Job, 0, len(feed.Items))
	for _, j := range feed.Items {
		id := strings.TrimSpace(j.GUID)
		if id == "" {
			id = strings.TrimSpace(j.Link)
		}
		if id == "" {
			continue
		}
		var places []string
		for _, l := range j.Locations {
			place := l.Name
			if place == "" {
				place = joinNonEmpty(", ", l.City, l.Country)
			}
			places = append(places, place)
		}
		out = append(out, jobs.Job{
			Source:      "teamtailor",
			ExternalID:  id,
			CompanyName: company,
			URL:         strings.TrimSpace(j.Link),
			Title:       j.Title,
			Location:    joinNonEmpty("; ", places...),
			Description: jobs.HTMLToText(j.Description),
			WorkMode:    teamtailorMode(j.RemoteStatus),
			PostedAt:    parseTime(j.PubDate, time.RFC1123Z, time.RFC1123),
		})
	}
	return out, nil
}

// teamtailorMode maps Teamtailor's remote status. "temporary" (remote for now) and
// anything unexpected stay unknown, so they match every work-mode preference.
func teamtailorMode(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "fully":
		return "remote"
	case "hybrid":
		return "hybrid"
	case "none":
		return "onsite"
	}
	return "unknown"
}
