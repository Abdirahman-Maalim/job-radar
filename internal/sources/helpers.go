package sources

import (
	"regexp"
	"strings"
	"time"
)

// Subdomain slugs (Recruitee) become part of a hostname, so they get a stricter rule
// than slugRe: one DNS label, no dots or underscores, so "acme.evil.com" can't be used.
var hostLabelRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// joinNonEmpty joins the parts that are not blank, e.g. city, region and country.
func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" && !containsFold(out, p) {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

// parseTime tries each layout and returns nil when none fits: a bad date is not worth
// dropping the job for.
func parseTime(s string, layouts ...string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

// modeFromFlags turns an ATS's remote/hybrid/on-site flags into our work_mode values.
// Hybrid is checked first because some systems set remote=true for hybrid jobs too.
func modeFromFlags(remote, hybrid, onsite bool) string {
	switch {
	case hybrid:
		return "hybrid"
	case remote:
		return "remote"
	case onsite:
		return "onsite"
	}
	return "unknown"
}
