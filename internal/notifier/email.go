package notifier

import (
	"fmt"
	"net/url"
	"strings"
	"time"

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

// Digest builds one alert email. Job fields come from the internet, so the email is
// plain text (no HTML that could be injected) and each field is already one line.
func Digest(to string, list []Job, baseURL, unsubToken, manageToken string) mail.Message {
	n := len(list)
	noun := "match"
	if n != 1 {
		noun = "matches"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%d new job %s for your alerts:\n\n", n, noun)
	for i, j := range list {
		fmt.Fprintf(&b, "%d. %s\n   %s", i+1, j.Title, j.Company)
		if j.Location != "" {
			b.WriteString(" | " + j.Location)
		}
		if j.WorkMode != "" && j.WorkMode != "unknown" {
			b.WriteString(" | " + j.WorkMode)
		}
		if ago := postedAgo(j.PostedAt, time.Now()); ago != "" {
			b.WriteString(" | " + ago)
		}
		b.WriteString("\n   " + j.URL + "\n\n")
	}
	b.WriteString("Apply on the company's own site. We never ask you for money or documents.\n\n")
	b.WriteString("You get these emails because you signed up for job alerts.\n")
	b.WriteString("Change your languages or alerts, or delete your data: " + baseURL + "/manage#token=" + manageToken + "\n")
	b.WriteString("Unsubscribe: " + baseURL + "/unsubscribe#token=" + unsubToken + "\n")

	oneClick := baseURL + "/api/unsubscribe?token=" + url.QueryEscape(unsubToken)
	return mail.Message{
		To:      to,
		Subject: fmt.Sprintf("%d new job %s", n, noun),
		Body:    b.String(),
		Headers: map[string]string{
			"List-Unsubscribe":      "<" + oneClick + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	}
}
