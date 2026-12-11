package classify

import "testing"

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
