package classify

import (
	"fmt"
	"testing"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

func TestNativeTitles(t *testing.T) {
	for _, tc := range []struct{ title, services, langs string }{
		{"Intérprete de inglés y español", "[interpreting]", "[en es]"},
		{"Traductor Inglés-Español (freelance)", "[translation]", "[en es]"},
		{"Traducteur anglais-français", "[translation]", "[en fr]"},
		{"Übersetzer Deutsch-Englisch (m/w/d)", "[translation]", "[de en]"},
		{"Tradutor Português-Inglês", "[translation]", "[en pt]"},
		{"Turjumaan Soomaali iyo Ingiriis", "[interpreting]", "[en so]"},
		{"Mkalimani wa Kiswahili na Kiingereza", "[interpreting]", "[en sw]"},
		{"مترجم لغة عربية", "[translation]", "[ar]"},
		{"日本語翻訳者", "[translation]", "[ja]"},
		{"中文口译员", "[interpreting]", "[zh]"},
		{"Interprète LSF", "[interpreting]", "[]"}, // sign language codes come later
		// Mixed English and native words.
		{"Spanish Interpreter / Intérprete de español", "[interpreting]", "[es]"},
		// Still not language work.
		{"Gerente de cuentas (inglés)", "[]", "[]"},
		{"Interpreter Manager", "[]", "[]"}, // office roles stay out
	} {
		j := Apply(jobs.Job{Title: tc.title})
		if got := fmt.Sprint(j.ServiceTypes); got != tc.services {
			t.Errorf("%q: services %s, want %s", tc.title, got, tc.services)
		}
		if got := fmt.Sprint(j.Languages); got != tc.langs {
			t.Errorf("%q: languages %s, want %s", tc.title, got, tc.langs)
		}
	}
}

func TestNativeNamesNeedWholeWords(t *testing.T) {
	// "frans" (Dutch for French) must not match inside "Franscesca", nor "tolk" inside "Tolkien".
	for _, text := range []string{"Franscesca's team", "Tolkien fan club", "Deutschland office", "arabesque design"} {
		if got := nativeLanguageCodes(text); len(got) != 0 {
			t.Errorf("nativeLanguageCodes(%q) = %v, want none", text, got)
		}
		if tr, in := nativeServices(text); tr || in {
			t.Errorf("nativeServices(%q) = %v %v, want none", text, tr, in)
		}
	}
}
