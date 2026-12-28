// Package emails renders the HTML version of every email we send. The plain-text
// version stays the main one: it's built by each sender, and every client can show it.
//
// Job titles, companies and locations come from the internet, so the HTML goes only
// through html/template: it escapes every value for where it lands (text, attribute or
// link), and a link that isn't http(s) can never become a working href.
package emails

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"net/url"
)

//go:embed templates/*.html
var files embed.FS

var tmpl = template.Must(template.New("").Funcs(template.FuncMap{
	"weblink": webLink,
	"btn":     func(url, text string) map[string]string { return map[string]string{"URL": url, "Text": text} },
}).ParseFS(files, "templates/*.html"))

// Site is what every email shows: the name, and where links point.
type Site struct {
	Name    string
	BaseURL string
}

// Footer links; empty ones are left out.
type Footer struct {
	ManageURL string // settings page, with the signed token
	UnsubURL  string
	Why       string // one line: why this person gets this email
}

type ConfirmData struct {
	Site     Site
	Footer   Footer
	Link     string
	Pairs    []string // "English → Somali"
	Services []string // "interpreting"
}

type DigestJob struct {
	Title, Company, Meta, URL string // Meta: "Nairobi · remote · posted today"
	Via, ViaURL               string // the job board it came from, if any: "Adzuna"
}

type DigestData struct {
	Site    Site
	Heading string // "3 new jobs for your alerts"
	Jobs    []DigestJob
	Footer  Footer
}

type LinkData struct {
	Site   Site
	Footer Footer
	Link   string
}

type ReminderData struct {
	Site      Site
	Until     string // "14 December 2026"
	FreePairs int
	MPesa     bool   // they live in Kenya, so they pay with M-Pesa
	Link      string // settings page, where they renew
	Footer    Footer
}

func Confirm(d ConfirmData) (string, error)   { return render("confirm", d) }
func Digest(d DigestData) (string, error)     { return render("digest", d) }
func ManageLink(d LinkData) (string, error)   { return render("manage-link", d) }
func DeleteLink(d LinkData) (string, error)   { return render("delete-link", d) }
func Reminder(d ReminderData) (string, error) { return render("reminder", d) }

func render(name string, data any) (string, error) {
	var b bytes.Buffer
	if err := tmpl.ExecuteTemplate(&b, name, data); err != nil {
		return "", fmt.Errorf("emails: %s: %w", name, err)
	}
	return b.String(), nil
}

// webLink returns the address only if it's an absolute http(s) link, else "".
// (html/template would neuter javascript: and friends anyway; this also drops
// relative or malformed addresses that would point somewhere odd.)
func webLink(s string) string {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return s
}
