package notifier

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
)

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
