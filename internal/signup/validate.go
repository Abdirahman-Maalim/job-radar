// Package signup handles double opt-in registration.
package signup

import (
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Abdirahman-Maalim/job-radar/internal/plan"
)

const (
	// MaxLanguagePairs is the most any plan allows; each plan's own limit (2 free, 6 paid)
	// is checked where the plan is known: sign-up (always free) and self-service.
	MaxLanguagePairs = plan.PaidLanguagePairs
	maxWorkCountries = 50
)

type LanguagePair struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type Request struct {
	Name           string         `json:"name"`
	Email          string         `json:"email"`
	ServiceTypes   []string       `json:"service_types"`
	LanguagePairs  []LanguagePair `json:"language_pairs"`
	WorkTypes      []string       `json:"work_types"`
	WorkModes      []string       `json:"work_modes"`
	Country        string         `json:"country"`
	City           string         `json:"city"`
	WorkCountries  []string       `json:"work_countries"`
	AlertFrequency string         `json:"alert_frequency"`
	Consent        bool           `json:"consent"`
}

var (
	serviceTypes = set("translation", "interpreting", "transcription", "ai_training")
	workTypes    = set("freelance", "full_time", "part_time")
	workModes    = set("remote", "onsite", "hybrid")
	frequencies  = set("instant", "daily", "weekly")
	langRe       = regexp.MustCompile(`^[a-z]{2,3}$`)
	countryRe    = regexp.MustCompile(`^[A-Z]{2}$`)
)

// Validate returns a normalized copy of r and a map of field -> problem. Empty map means valid.
func Validate(r Request) (Request, map[string]string) {
	errs := map[string]string{}
	var out Request
	var msg string

	out.Name = strings.TrimSpace(r.Name)
	if msg = checkText(out.Name, 1, 100); msg != "" {
		errs["name"] = msg
	}

	out.Email = strings.ToLower(strings.TrimSpace(r.Email))
	if !validEmail(out.Email) {
		errs["email"] = "must be a valid email address"
	}

	if out.ServiceTypes, msg = pick(r.ServiceTypes, serviceTypes); msg != "" {
		errs["service_types"] = msg
	}
	if out.WorkTypes, msg = pick(r.WorkTypes, workTypes); msg != "" {
		errs["work_types"] = msg
	}
	if out.WorkModes, msg = pick(r.WorkModes, workModes); msg != "" {
		errs["work_modes"] = msg
	}
	if out.LanguagePairs, msg = pairs(r.LanguagePairs); msg != "" {
		errs["language_pairs"] = msg
	}

	out.Country = strings.ToUpper(strings.TrimSpace(r.Country))
	if !countryRe.MatchString(out.Country) {
		errs["country"] = "must be a 2-letter country code such as KE"
	}

	out.City = strings.TrimSpace(r.City)
	needsCity := slices.Contains(out.WorkModes, "onsite") || slices.Contains(out.WorkModes, "hybrid")
	switch {
	case needsCity && out.City == "":
		errs["city"] = "is required for on-site or hybrid work"
	case out.City != "":
		if msg = checkText(out.City, 1, 100); msg != "" {
			errs["city"] = msg
		}
	}

	if out.WorkCountries, msg = countries(r.WorkCountries); msg != "" {
		errs["work_countries"] = msg
	}

	out.AlertFrequency = strings.ToLower(strings.TrimSpace(r.AlertFrequency))
	if out.AlertFrequency == "" {
		out.AlertFrequency = "instant"
	}
	if !frequencies[out.AlertFrequency] {
		errs["alert_frequency"] = "must be instant, daily or weekly"
	}

	out.Consent = r.Consent
	if !out.Consent {
		errs["consent"] = "you must agree to receive job alerts"
	}
	return out, errs
}

func checkText(s string, minLen, maxLen int) string {
	n := utf8.RuneCountInString(s)
	switch {
	case n < minLen:
		return "is required"
	case n > maxLen:
		return fmt.Sprintf("must be at most %d characters", maxLen)
	case !utf8.ValidString(s) || strings.IndexFunc(s, unicode.IsControl) >= 0:
		return "contains invalid characters"
	}
	return ""
}

func validEmail(s string) bool {
	if len(s) < 3 || len(s) > 254 {
		return false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s { // rejects "Name <x@y.z>" forms and anything mail would rewrite
		return false
	}
	at := strings.LastIndex(s, "@")
	return at > 0 && strings.Contains(s[at+1:], ".")
}

// pick trims, lowercases and de-duplicates values; every value must be allowed and at least one is required.
func pick(values []string, allowed map[string]bool) ([]string, string) {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range values {
		v = strings.ToLower(strings.TrimSpace(v))
		if !allowed[v] {
			return nil, "contains an unknown option"
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil, "choose at least one option"
	}
	return out, ""
}

func pairs(in []LanguagePair) ([]LanguagePair, string) {
	if len(in) == 0 {
		return nil, "add at least one language pair"
	}
	if len(in) > MaxLanguagePairs {
		return nil, fmt.Sprintf("add at most %d language pairs", MaxLanguagePairs)
	}
	out := []LanguagePair{}
	seen := map[LanguagePair]bool{}
	for _, p := range in {
		p.Source = strings.ToLower(strings.TrimSpace(p.Source))
		p.Target = strings.ToLower(strings.TrimSpace(p.Target))
		if !langRe.MatchString(p.Source) || !langRe.MatchString(p.Target) {
			return nil, "use language codes such as en, so or sw"
		}
		if p.Source == p.Target {
			return nil, "source and target languages must be different"
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, ""
}

func countries(in []string) ([]string, string) {
	if len(in) > maxWorkCountries {
		return nil, fmt.Sprintf("choose at most %d countries", maxWorkCountries)
	}
	out := []string{} // never nil: the database column is NOT NULL
	seen := map[string]bool{}
	for _, c := range in {
		c = strings.ToUpper(strings.TrimSpace(c))
		if !countryRe.MatchString(c) {
			return nil, "use 2-letter country codes such as US or GB"
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out, ""
}

func set(values ...string) map[string]bool {
	m := make(map[string]bool, len(values))
	for _, v := range values {
		m[v] = true
	}
	return m
}
