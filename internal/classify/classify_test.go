package classify

import (
	"slices"
	"testing"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

func TestApply(t *testing.T) {
	tests := []struct {
		name     string
		job      jobs.Job
		services []string
		langs    []string
		mode     string
	}{
		// --- Service types and languages from the title ---
		{"simple interpreter",
			jobs.Job{Title: "Somali Interpreter", Location: "Remote - US"},
			[]string{"interpreting"}, []string{"so"}, "remote"},
		{"two languages, multi-word name",
			jobs.Job{Title: "Over-the-Phone Interpreter - Spanish & Haitian Creole"},
			[]string{"interpreting"}, []string{"es", "ht"}, "unknown"},
		{"translator with English pair",
			jobs.Job{Title: "English to Swahili Translator", Location: "Nairobi (Hybrid)"},
			[]string{"translation"}, []string{"en", "sw"}, "hybrid"},
		{"AI rater",
			jobs.Job{Title: "Search Quality Rater (Turkish)"},
			[]string{"ai_training"}, []string{"tr"}, "unknown"},
		{"language specialist in AI context",
			jobs.Job{Title: "Amharic Language Specialist", Description: "Help train AI models."},
			[]string{"ai_training"}, []string{"am"}, "unknown"},
		{"sign language acronym",
			jobs.Job{Title: "ASL Interpreter", Location: "On-site, Chicago"},
			[]string{"interpreting"}, []string{"ase"}, "onsite"},

		// --- Real titles from the first scan ---
		{"Tibetan is recognised",
			jobs.Job{Title: "Tibetan Contract Interpreter", Description: "We also offer American Sign Language and English services."},
			[]string{"interpreting"}, []string{"bo"}, "unknown"},
		{"Cambodian maps to Khmer",
			jobs.Job{Title: "Onsite Contract Cambodian Interpreters"},
			[]string{"interpreting"}, []string{"km"}, "onsite"},
		{"aliases normalise to one code",
			jobs.Job{Title: "Farsi / Persian Translator"},
			[]string{"translation"}, []string{"fa"}, "unknown"},

		// --- Description fallback ---
		{"languages from description when title has none",
			jobs.Job{Title: "Medical Interpreter", Description: "Fluency in Somali and English required."},
			[]string{"interpreting"}, []string{"so"}, "unknown"},
		{"generic posting: English in the description is ignored",
			jobs.Job{Title: "Onsite Contract Interpreters", Description: "Must be fluent in English."},
			[]string{"interpreting"}, []string{}, "onsite"},
		{"title languages win over description",
			jobs.Job{Title: "French Translator", Description: "Polish your skills. Spanish is a plus."},
			[]string{"translation"}, []string{"fr"}, "unknown"},

		// --- Matching edge cases (review points) ---
		{"longest name wins: Cape Verdean Creole",
			jobs.Job{Title: "Cape Verdean Creole Interpreter"},
			[]string{"interpreting"}, []string{"kea"}, "unknown"},
		{"short names need whole words: Twi not inside Twitter, Ewe not inside Lewes",
			jobs.Job{Title: "Translator for Twitter posts, Lewes office"},
			[]string{"translation"}, []string{}, "unknown"},
		{"ALL-CAPS title still matches",
			jobs.Job{Title: "SPANISH INTERPRETER"},
			[]string{"interpreting"}, []string{"es"}, "unknown"},
		{"ALL-CAPS title keeps acronyms",
			jobs.Job{Title: "ASL INTERPRETER - REMOTE"},
			[]string{"interpreting"}, []string{"ase"}, "remote"},
		{"lowercase polish is not Polish",
			jobs.Job{Title: "Proofreader", Description: "You will polish texts."},
			[]string{"translation"}, []string{}, "unknown"},

		// --- Things that must NOT count as language work ---
		{"office role at a language company is excluded",
			jobs.Job{Title: "Interpreter Scheduling Coordinator", Description: "Spanish preferred"},
			[]string{}, []string{}, "unknown"},
		{"analyst who interprets data is not an interpreter",
			jobs.Job{Title: "Data Analyst", Description: "Interpret data for Spanish markets."},
			[]string{}, []string{}, "unknown"},

		// --- Work mode ---
		{"existing work mode from the source is kept",
			jobs.Job{Title: "Swahili Translator", WorkMode: "remote", Location: "Nairobi office"},
			[]string{"translation"}, []string{"sw"}, "remote"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Apply(tt.job)
			if !slices.Equal(got.ServiceTypes, tt.services) {
				t.Errorf("service types = %v, want %v", got.ServiceTypes, tt.services)
			}
			if !slices.Equal(got.Languages, tt.langs) {
				t.Errorf("languages = %v, want %v", got.Languages, tt.langs)
			}
			if got.WorkMode != tt.mode {
				t.Errorf("work mode = %q, want %q", got.WorkMode, tt.mode)
			}
			if got.ServiceTypes == nil || got.Languages == nil {
				t.Error("slices must never be nil: the database columns are NOT NULL")
			}
		})
	}
}

// Every code must fit the database and the sign-up validation (2–3 lowercase letters).
func TestLanguageCodesAreValid(t *testing.T) {
	for name, code := range languageCodes {
		if len(code) < 2 || len(code) > 3 || code != toLower(code) {
			t.Errorf("%q maps to invalid code %q", name, code)
		}
	}
}

func toLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
