package classify

import (
	"fmt"
	"testing"
)

func TestWorkTypes(t *testing.T) {
	for _, tc := range []struct{ employment, title, want string }{
		// The careers systems' own wording.
		{"Full-time", "Spanish Interpreter", "[full_time]"},            // Lever
		{"FullTime", "Linguist", "[full_time]"},                        // Ashby
		{"PartTime", "Linguist", "[part_time]"},                        // Ashby
		{"Contract", "Linguist", "[freelance]"},                        // Ashby, Lever
		{"Contractor", "Translator", "[freelance]"},                    // SmartRecruiters
		{"fulltime_permanent", "Translator", "[full_time]"},            // Recruitee
		{"part-time permanent", "Translator", "[part_time]"},           // Personio: not full-time
		{"full-time freelance", "Translator", "[freelance full_time]"}, // Personio
		{"Temporary", "Translator", "[freelance]"},
		// Real values from the first scan with this code.
		{"Full Time/Part Time", "Linguist", "[full_time part_time]"},           // Lever: both, not part-time only
		{"full-or-part-time permanent", "Translator", "[full_time part_time]"}, // Personio
		{"Temporary/Contract", "Linguist", "[freelance]"},                      // Lever
		{"Freelance-Remote", "Linguist", "[freelance]"},                        // Lever
		{"Part-time Employee", "Linguist", "[part_time]"},                      // Lever
		{"Remote", "Linguist", "[]"},                                           // Lever field used for work mode
		{"Full-time", "Interpreter - Part Time", "[full_time part_time]"},      // system and title disagree: both
		{"permanent", "Translator", "[full_time]"},
		{"Intern", "Translator", "[]"},
		// From the title, when the system doesn't say.
		{"", "Installer/Trainer Part Time", "[part_time]"},
		{"", "Tibetan Contract Interpreter", "[freelance]"},
		{"", "Freelance Somali Translator", "[freelance]"},
		{"", "Per Diem Medical Interpreter", "[freelance]"},
		{"", "Spanish Interpreter - Full Time", "[full_time]"},
		{"", "Somali Interpreter", "[]"},   // doesn't say: open to everyone
		{"", "Contracts Specialist", "[]"}, // "Contracts" isn't contract work
	} {
		if got := fmt.Sprint(workTypes(tc.employment, tc.title)); got != tc.want {
			t.Errorf("workTypes(%q, %q) = %s, want %s", tc.employment, tc.title, got, tc.want)
		}
	}
}

func TestDescriptionMode(t *testing.T) {
	for desc, want := range map[string]string{
		"This is a fully remote role open to interpreters in Kenya.":    "remote",
		"You can work from home with a reliable connection.":            "remote",
		"This is a hybrid role: two days a week in our Nairobi office.": "hybrid",
		"This position is on-site at our hospital partners.":            "onsite",
		"We are a remote-friendly company with offices in Berlin.":      "unknown", // too vague
		"Remote interpreting experience is a plus.":                     "unknown", // not about this job
		"": "unknown",
	} {
		if got := descriptionMode(desc); got != want {
			t.Errorf("descriptionMode(%q) = %s, want %s", desc, got, want)
		}
	}
}
