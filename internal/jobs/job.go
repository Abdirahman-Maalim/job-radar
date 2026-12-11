// Package jobs defines the normalized job posting that every source produces.
package jobs

import (
	"crypto/sha256"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits match the CHECK constraints in the jobs table.
const (
	maxTitle          = 300
	maxCompany        = 200
	maxLocation       = 300
	maxEmploymentType = 100
	maxDescription    = 100_000
	maxURL            = 2048
	maxExternalID     = 500
)

var ErrInvalid = errors.New("invalid job")

type Job struct {
	Source       string // e.g. "greenhouse"
	ExternalID   string // the source's own ID for this posting
	CompanyName  string
	URL          string
	Title        string
	Location     string
	Description  string
	WorkMode     string   // remote, onsite, hybrid or unknown
	Languages    []string // ISO codes, filled by the classifier
	ServiceTypes []string // translation, interpreting, transcription, ai_training
	Countries    []string // ISO codes the location names; empty means not limited to a known country
	// EmploymentType is the careers system's own wording, e.g. "Full-Time" or "Contract".
	EmploymentType string
	WorkTypes      []string // freelance, full_time, part_time; empty means the job doesn't say
	PostedAt       *time.Time
}

// Clean trims every field to the database limits and rejects jobs we must not store.
// All job data comes from the internet, so it is treated as untrusted.
func (j Job) Clean() (Job, error) {
	j.Title = truncate(oneLine(j.Title), maxTitle)
	j.CompanyName = truncate(oneLine(j.CompanyName), maxCompany)
	j.Location = truncate(oneLine(j.Location), maxLocation)
	j.EmploymentType = truncate(oneLine(j.EmploymentType), maxEmploymentType)
	j.Description = truncate(strings.TrimSpace(sanitize(j.Description)), maxDescription)
	j.ExternalID = strings.TrimSpace(sanitize(j.ExternalID))
	if j.Title == "" || j.CompanyName == "" || j.ExternalID == "" || len(j.ExternalID) > maxExternalID {
		return Job{}, ErrInvalid
	}
	u, ok := safeURL(j.URL)
	if !ok {
		return Job{}, ErrInvalid
	}
	j.URL = u
	switch j.WorkMode {
	case "remote", "onsite", "hybrid":
	default:
		j.WorkMode = "unknown"
	}
	return j, nil
}

// Fingerprint identifies the same job across sources (same company, title and location),
// so a job found on Greenhouse and in Google Alerts is stored once.
func (j Job) Fingerprint() []byte {
	key := norm(j.CompanyName) + "|" + norm(j.Title) + "|" + norm(j.Location)
	h := sha256.Sum256([]byte(key))
	return h[:]
}

// safeURL allows only absolute http(s) links: no javascript:, data: or relative URLs.
func safeURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(sanitize(raw)))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", false
	}
	s := u.String()
	if len(s) > maxURL {
		return "", false
	}
	return s, true
}

// sanitize removes bytes PostgreSQL rejects in text columns: NUL and invalid UTF-8.
func sanitize(s string) string {
	return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
}

func oneLine(s string) string { return strings.Join(strings.Fields(sanitize(s)), " ") }

func norm(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// truncate cuts by characters, not bytes, so multi-byte letters are never split.
func truncate(s string, maxLen int) string {
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	return string([]rune(s)[:maxLen])
}
