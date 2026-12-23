package notifier

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/emails"
	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
)

// postedAgo says how fresh a job is: "posted today", "posted 3 days ago". It says nothing
// for jobs older than 30 days, since many long-running postings are still hiring and an
// old date would only put people off, and nothing when the date is unknown.
func postedAgo(posted *time.Time, now time.Time) string {
	if posted == nil {
		return ""
	}
	days := int(now.UTC().Truncate(24*time.Hour).Sub(posted.UTC().Truncate(24*time.Hour)).Hours() / 24)
	switch {
	case days < 0 || days > 30:
		return ""
	case days == 0:
		return "posted today"
	case days == 1:
		return "posted yesterday"
	}
	return fmt.Sprintf("posted %d days ago", days)
}

// Digest builds one alert email. Job fields come from the internet: the text version
// has them on single lines, and the HTML version escapes them (internal/emails).
func Digest(site emails.Site, to string, list []Job, unsubToken, manageToken string) mail.Message {
	n := len(list)
	noun := "match"
	if n != 1 {
		noun = "matches"
	}
	manageURL := site.BaseURL + "/manage#token=" + manageToken
	unsubURL := site.BaseURL + "/unsubscribe#token=" + unsubToken

	var b strings.Builder
	htmlJobs := make([]emails.DigestJob, len(list))
	fmt.Fprintf(&b, "%d new job %s for your alerts:\n\n", n, noun)
	for i, j := range list {
		var meta []string
		if j.Location != "" {
			meta = append(meta, j.Location)
		}
		if j.WorkMode != "" && j.WorkMode != "unknown" {
			meta = append(meta, j.WorkMode)
		}
		if ago := postedAgo(j.PostedAt, time.Now()); ago != "" {
			meta = append(meta, ago)
		}
		fmt.Fprintf(&b, "%d. %s\n   %s", i+1, j.Title, j.Company)
		for _, m := range meta {
			b.WriteString(" | " + m)
		}
		b.WriteString("\n   " + j.URL + "\n")
		via, viaURL := boardCredit(j.Source, j.URL)
		if via != "" {
			b.WriteString("   via " + via + " (" + viaURL + ")\n")
		}
		b.WriteString("\n")
		htmlJobs[i] = emails.DigestJob{Title: j.Title, Company: j.Company, Meta: strings.Join(meta, " · "), URL: j.URL,
			Via: via, ViaURL: viaURL}
	}
	b.WriteString("Apply on the company's own site. We never ask you for money or documents.\n\n")
	b.WriteString("You get these emails because you signed up for job alerts.\n")
	b.WriteString("Change your languages or alerts, or delete your data: " + manageURL + "\n")
	b.WriteString("Unsubscribe: " + unsubURL + "\n")

	oneClick := site.BaseURL + "/api/unsubscribe?token=" + url.QueryEscape(unsubToken)
	msg := mail.Message{
		To:      to,
		Subject: fmt.Sprintf("%d new job %s", n, noun),
		Body:    b.String(),
		Headers: map[string]string{
			"List-Unsubscribe":      "<" + oneClick + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	}
	// If the HTML can't be built the text version still goes out.
	msg.HTML, _ = emails.Digest(emails.DigestData{Site: site, Heading: fmt.Sprintf("%d new job %s for your alerts", n, noun),
		Jobs: htmlJobs, Footer: emails.Footer{ManageURL: manageURL, UnsubURL: unsubURL,
			Why: "You get these emails because you signed up for job alerts."}})
	return msg
}

// boardCredit names the job board a listing came from, linked to its site, as the
// boards ask. Adzuna: each listing labelled "Adzuna", linked to adzuna.co.uk. Jooble:
// credit linked to the country's own Jooble site, which is the one in the job's link.
func boardCredit(source, jobURL string) (name, link string) {
	switch source {
	case "adzuna":
		return "Adzuna", "https://www.adzuna.co.uk"
	case "jooble":
		if u, err := url.Parse(jobURL); err == nil && strings.HasSuffix(u.Host, ".jooble.org") {
			return "Jooble", "https://" + u.Host
		}
		return "Jooble", "https://jooble.org"
	}
	return "", ""
}
