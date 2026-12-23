package classify

import (
	"regexp"
	"testing"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

func TestEveryLanguageHasADisplayName(t *testing.T) {
	for name, code := range languageCodes {
		if _, ok := languageNames[code]; !ok {
			t.Errorf("%s (%s) has no display name", name, code)
		}
	}
	if LanguageName("fa") != "Persian (Farsi)" || LanguageName("xx") != "XX" {
		t.Error("LanguageName")
	}
}

func TestLanguageSlugs(t *testing.T) {
	slugs := LanguageSlugs()
	if len(slugs) != len(languageNames) {
		t.Errorf("%d addresses for %d languages: two share one", len(slugs), len(languageNames))
	}
	ok := regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	for slug := range slugs {
		if !ok.MatchString(slug) {
			t.Errorf("%q isn't a clean address", slug)
		}
	}
	if slugs["somali"] != "so" || slugs["persian"] != "fa" || slugs["american-sign-language"] != "ase" {
		t.Error("LanguageSlugs")
	}
}

func TestEnglishOnlyJobsGetTheirCountryFromTheTitle(t *testing.T) {
	for title, want := range map[string]string{
		"Search Engine Evaluator - English (India)":                      "IN",
		"Maps Personalization Relevance Rater - English (New Zealand)":   "NZ",
		"Andromeda Delta - Audio Transcription Reviewer English (US)":    "US",
		"Maps Personalization Relevance Rater - English (United States)": "US",
	} {
		j := Apply(jobs.Job{Title: title, Location: ""})
		if len(j.Countries) != 1 || j.Countries[0] != want || len(j.Languages) != 1 || j.Languages[0] != "en" {
			t.Errorf("%s: countries %v languages %v, want %s", title, j.Countries, j.Languages, want)
		}
	}
	// A location wins; and jobs with other languages are left alone.
	if j := Apply(jobs.Job{Title: "Search Engine Evaluator - English (India)", Location: "Remote - Ireland"}); len(j.Countries) != 1 || j.Countries[0] != "IE" {
		t.Errorf("location must win: %v", j.Countries)
	}
	if j := Apply(jobs.Job{Title: "Somali Interpreter - English (US)"}); len(j.Countries) != 0 {
		t.Errorf("Somali job got a country from the title: %v", j.Countries)
	}
	if j := Apply(jobs.Job{Title: "English into Cherokee Translation Project"}); len(j.Languages) != 2 {
		t.Errorf("Cherokee: %v", j.Languages)
	}
}
