// Package classify detects service type, languages and work mode in job postings.
package classify

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// languageCodes maps language names, as written in English job posts, to ISO 639 codes.
// Matching is case-sensitive, so "polish the UI" is not Polish.
var languageCodes = map[string]string{
	"Afrikaans": "af", "Albanian": "sq", "Amharic": "am", "Arabic": "ar", "Armenian": "hy",
	"Azerbaijani": "az", "Bengali": "bn", "Bangla": "bn", "Bosnian": "bs", "Bulgarian": "bg",
	"Burmese": "my", "Cantonese": "yue", "Catalan": "ca", "Chinese": "zh", "Mandarin": "zh",
	"Croatian": "hr", "Czech": "cs", "Danish": "da", "Dari": "prs", "Dutch": "nl", "Flemish": "nl",
	"English": "en", "Estonian": "et", "Farsi": "fa", "Persian": "fa", "Filipino": "fil",
	"Tagalog": "tl", "Finnish": "fi", "French": "fr", "Georgian": "ka", "German": "de",
	"Greek": "el", "Gujarati": "gu", "Haitian Creole": "ht", "Hausa": "ha", "Hebrew": "he",
	"Hindi": "hi", "Hmong": "hmn", "Hungarian": "hu", "Icelandic": "is", "Igbo": "ig",
	"Indonesian": "id", "Italian": "it", "Japanese": "ja", "Kannada": "kn", "Kazakh": "kk",
	"Khmer": "km", "Kinyarwanda": "rw", "Kirundi": "rn", "Korean": "ko", "Kurdish": "ku",
	"Lao": "lo", "Latvian": "lv", "Lingala": "ln", "Lithuanian": "lt", "Macedonian": "mk",
	"Malay": "ms", "Malayalam": "ml", "Marathi": "mr", "Mongolian": "mn", "Nepali": "ne",
	"Norwegian": "no", "Oromo": "om", "Pashto": "ps", "Polish": "pl", "Portuguese": "pt",
	"Punjabi": "pa", "Romanian": "ro", "Russian": "ru", "Serbian": "sr", "Sinhala": "si",
	"Slovak": "sk", "Slovenian": "sl", "Somali": "so", "Spanish": "es", "Swahili": "sw",
	"Swedish": "sv", "Tamil": "ta", "Telugu": "te", "Thai": "th", "Tigrinya": "ti",
	"Turkish": "tr", "Ukrainian": "uk", "Urdu": "ur", "Uzbek": "uz", "Vietnamese": "vi",
	"Wolof": "wo", "Yoruba": "yo", "Zulu": "zu", "Rohingya": "rhg", "Quechua": "qu",
	"Navajo": "nv", "Cherokee": "chr", "American Sign Language": "ase", "ASL": "ase",
	"British Sign Language": "bfi", "BSL": "bfi",
	"Cambodian": "km", "Cape Verdean": "kea", "Cape Verdean Creole": "kea", "Chuukese": "chk",
	"Tibetan": "bo", "Marshallese": "mh", "Pohnpeian": "pon", "Tongan": "to", "Samoan": "sm",
	"Hakka": "hak", "Mixtec": "mix", "Zapotec": "zap", "Garifuna": "cab", "Ilocano": "ilo",
	"Cebuano": "ceb", "Moldovan": "ro", "Fula": "ff", "Fulani": "ff", "Mandinka": "mnk",
	"Twi": "tw", "Ewe": "ee", "Bambara": "bm", "Krio": "kri", "Shona": "sn", "Xhosa": "xh",
	"Sesotho": "st", "Setswana": "tn", "Luganda": "lg", "Nuer": "nus", "Dinka": "din",
	"Kurmanji": "kmr", "Sorani": "ckb", "Uyghur": "ug",
	"Galician": "gl", "Valencian": "ca", "Basque": "eu", "Welsh": "cy", "Irish": "ga", "Maltese": "mt", "Luxembourgish": "lb",
}

// languageRe matches any language name; longer names come first so
// "Haitian Creole" wins over shorter overlapping names.
var languageRe = func() *regexp.Regexp {
	names := make([]string, 0, len(languageCodes))
	for n := range languageCodes {
		names = append(names, regexp.QuoteMeta(n))
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	return regexp.MustCompile(`\b(` + strings.Join(names, "|") + `)\b`)
}()

// languages returns the sorted, de-duplicated ISO codes of languages named in text.
func languages(text string) []string {
	seen := map[string]bool{}
	for _, name := range languageRe.FindAllString(text, -1) {
		seen[languageCodes[name]] = true
	}
	for _, code := range nativeLanguageCodes(text) {
		seen[code] = true
	}
	out := make([]string, 0, len(seen))
	for code := range seen {
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}

// withTitleCase lets ALL-CAPS titles like "SPANISH INTERPRETER" match: it appends a
// Title-Case copy ("Spanish Interpreter") and keeps the original, so acronyms like
// ASL still match. Normal mixed-case text is returned unchanged, which keeps the
// "polish the UI" protection.
func withTitleCase(s string) string {
	if strings.ToUpper(s) != s || strings.ToLower(s) == s {
		return s // not shouting, or no letters at all
	}
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		r, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[size:]
	}
	return s + " " + strings.Join(words, " ")
}
