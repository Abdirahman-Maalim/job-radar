package classify

import (
	"regexp"
	"slices"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

var (
	translationRe   = regexp.MustCompile(`(?i)\b(translat(or|ors|ion|ing)|linguist|proofreader|subtitler|post[- ]?editor|locali[sz]ation (linguist|specialist|reviewer|tester))\b`)
	interpretingRe  = regexp.MustCompile(`(?i)\binterpret(er|ers|ing)\b`)
	transcriptionRe = regexp.MustCompile(`(?i)\b(transcri(ber|bers|ption|ptionist)|captioner)\b`)
	aiTrainingRe    = regexp.MustCompile(`(?i)\b(ai (trainer|tutor|writer)|rater|evaluator|annotator|data label(l)?er|prompt writer)\b`)
	languageRoleRe  = regexp.MustCompile(`(?i)\blanguage (specialist|expert|consultant|lead)\b`)
	aiContextRe     = regexp.MustCompile(`(?i)\b(ai|llm|machine learning|generative|model training)\b`)
	// Office roles at language companies are not language work for our users.
	excludeRe = regexp.MustCompile(`(?i)\b(manager|coordinator|sales|account|engineer|developer|recruiter|director|analyst|marketing)\b`)

	hybridRe = regexp.MustCompile(`(?i)\bhybrid\b`)
	remoteRe = regexp.MustCompile(`(?i)\b(remote|work from home|wfh)\b`)
	onsiteRe = regexp.MustCompile(`(?i)\b(on-?site|in-office|in person)\b`)

	// "Search Engine Evaluator - English (India)": English work for one country's market.
	englishLocaleRe = regexp.MustCompile(`(?i)\bEnglish\s*\(([^()]{2,40})\)`)
)

// Apply fills in ServiceTypes, Languages, Countries, WorkTypes and (if unknown) WorkMode. Slices are never nil.
func Apply(j jobs.Job) jobs.Job {
	j.ServiceTypes = serviceTypes(j.Title, j.Description)
	j.Languages = []string{}
	if len(j.ServiceTypes) > 0 {
		// The title is the most reliable signal; fall back to the description
		// only when the title names no language.
		j.Languages = languages(withTitleCase(j.Title))
		if len(j.Languages) == 0 {
			// Descriptions are written in English, so "English" there says nothing about the job.
			j.Languages = slices.DeleteFunc(languages(j.Description), func(c string) bool { return c == "en" })
		}
	}
	if j.WorkMode == "" || j.WorkMode == "unknown" {
		j.WorkMode = workMode(j.Title + " " + j.Location)
	}
	if j.WorkMode == "unknown" {
		j.WorkMode = descriptionMode(j.Description)
	}
	j.Countries = Countries(j.Location)
	// English-only jobs (raters, evaluators, transcribers) are often for one country's
	// market, named only in the title. The matcher offers them by country, so read it.
	if len(j.Countries) == 0 && slices.Equal(j.Languages, []string{"en"}) {
		if m := englishLocaleRe.FindStringSubmatch(j.Title); m != nil {
			j.Countries = Countries(m[1])
		}
	}
	j.WorkTypes = workTypes(j.EmploymentType, j.Title)
	return j
}

func serviceTypes(title, description string) []string {
	out := []string{}
	if excludeRe.MatchString(title) {
		return out
	}
	trNative, inNative := nativeServices(title)
	if translationRe.MatchString(title) || trNative {
		out = append(out, "translation")
	}
	if interpretingRe.MatchString(title) || inNative {
		out = append(out, "interpreting")
	}
	if transcriptionRe.MatchString(title) {
		out = append(out, "transcription")
	}
	ai := aiTrainingRe.MatchString(title)
	if languageRoleRe.MatchString(title) {
		// "Language Specialist" is AI data work at companies like Appen, otherwise translation.
		if aiContextRe.MatchString(description) {
			ai = true
		} else if !slices.Contains(out, "translation") {
			out = append(out, "translation")
		}
	}
	if ai {
		out = append(out, "ai_training")
	}
	return out
}

func workMode(text string) string {
	switch {
	case hybridRe.MatchString(text):
		return "hybrid"
	case remoteRe.MatchString(text):
		return "remote"
	case onsiteRe.MatchString(text):
		return "onsite"
	}
	return "unknown"
}
