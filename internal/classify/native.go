package classify

import (
	"regexp"
	"sort"
	"strings"
)

// Language names as postings in other languages write them: the language's own name
// (Español, Soomaali, العربية) and how Spanish, French, German, Portuguese, Swahili or
// Somali posts name other languages (inglés, anglais, Englisch, Kiingereza, Ingiriis).
// Matching ignores case, since Spanish and French write language names in lower case.
var nativeLanguages = map[string]string{
	// English as other languages write it.
	"inglés": "en", "ingles": "en", "anglais": "en", "englisch": "en", "inglês": "en", "inglese": "en",
	"engels": "en", "angielski": "en", "английский": "en", "ingilizce": "en", "kiingereza": "en",
	"ingiriis": "en", "الإنجليزية": "en", "الانجليزية": "en", "انجليزي": "en",
	"español": "es", "castellano": "es", "espagnol": "es", "spanisch": "es", "espanhol": "es", "spagnolo": "es",
	"français": "fr", "francés": "fr", "frances": "fr", "französisch": "fr", "francês": "fr", "francese": "fr",
	"frans": "fr", "francuski": "fr", "французский": "fr", "fransızca": "fr", "kifaransa": "fr", "faransiis": "fr",
	"الفرنسية": "fr",
	"deutsch":  "de", "alemán": "de", "aleman": "de", "allemand": "de", "alemão": "de", "tedesco": "de",
	"duits": "de", "niemiecki": "de", "немецкий": "de", "almanca": "de", "kijerumani": "de",
	"português": "pt", "portugués": "pt", "portugais": "pt", "portugiesisch": "pt", "portoghese": "pt",
	"italiano": "it", "italien": "it", "italienisch": "it",
	"nederlands": "nl", "polski": "pl",
	"русский": "ru", "ruso": "ru", "russe": "ru", "russisch": "ru", "russo": "ru",
	"українська": "uk", "türkçe": "tr", "turco": "tr", "turc": "tr", "türkisch": "tr",
	"العربية": "ar", "عربي": "ar", "عربية": "ar", "árabe": "ar", "arabe": "ar", "arabisch": "ar",
	"carabi": "ar", "kiarabu": "ar",
	"فارسی": "fa", "اردو": "ur", "हिन्दी": "hi", "हिंदी": "hi", "বাংলা": "bn",
	"kiswahili": "sw", "suajili": "sw",
	"soomaali": "so", "af-soomaali": "so", "af soomaali": "so", "somalí": "so", "kisomali": "so",
	"አማርኛ": "am", "amárico": "am", "ትግርኛ": "ti", "afaan oromoo": "om",
	"ελληνικά": "el", "עברית": "he", "svenska": "sv", "norsk": "no", "dansk": "da", "suomi": "fi",
	"čeština": "cs", "magyar": "hu", "română": "ro", "български": "bg", "српски": "sr", "srpski": "sr",
	"hrvatski": "hr", "català": "ca", "tiếng việt": "vi", "bahasa indonesia": "id", "bahasa melayu": "ms",
	"chino": "zh", "chinois": "zh", "chinesisch": "zh", "japonés": "ja", "japonais": "ja", "japanisch": "ja",
	"coreano": "ko", "coréen": "ko", "koreanisch": "ko",
}

// Chinese, Japanese and Korean don't put spaces between words, so these are found
// anywhere in the text instead of as whole words.
var cjkLanguages = map[string]string{
	"中文": "zh", "普通话": "zh", "汉语": "zh", "粤语": "yue", "日本語": "ja", "日语": "ja",
	"한국어": "ko", "韩语": "ko", "英語": "en", "英语": "en", "영어": "en",
}

// Job words in other languages, so "Intérprete de inglés y español" or "Turjumaan
// Soomaali" is recognised as language work at all. The languages are then read as usual.
var (
	nativeTranslation = map[string]string{
		"traductor": "", "traductora": "", "traducteur": "", "traductrice": "", "tradutor": "",
		"tradutora": "", "traduttore": "", "traduttrice": "", "übersetzer": "", "übersetzerin": "",
		"vertaler": "", "tłumacz": "", "переводчик": "", "переводчица": "", "çevirmen": "",
		"mtafsiri": "", "turjumid": "", "مترجم": "", "مترجمة": "",
	}
	nativeInterpreting = map[string]string{
		"intérprete": "", "interprete": "", "interprète": "", "dolmetscher": "", "dolmetscherin": "",
		"tolk": "", "tercüman": "", "mkalimani": "", "turjumaan": "", "turjubaan": "",
		"устный переводчик": "",
	}
	cjkTranslation  = []string{"翻译", "翻訳", "번역"}
	cjkInterpreting = []string{"口译", "通訳", "通译", "통역"}

	nativeLanguageRe    = wordsRe(nativeLanguages)
	nativeTranslationRe = wordsRe(nativeTranslation)
	nativeInterpretRe   = wordsRe(nativeInterpreting)
)

// nativeLanguageCodes returns the codes of languages named in other languages' words.
func nativeLanguageCodes(text string) []string {
	seen := map[string]bool{}
	for _, m := range findAllWords(nativeLanguageRe, text) {
		seen[nativeLanguages[strings.ToLower(m)]] = true
	}
	for name, code := range cjkLanguages {
		if strings.Contains(text, name) {
			seen[code] = true
		}
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// nativeServices reports job words in other languages: translator, interpreter.
func nativeServices(title string) (translation, interpreting bool) {
	translation = nativeTranslationRe.MatchString(title) || containsAny(title, cjkTranslation)
	interpreting = nativeInterpretRe.MatchString(title) || containsAny(title, cjkInterpreting)
	return translation, interpreting
}

func containsAny(text string, words []string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

// findAllWords returns every whole-word match of a wordsRe. Neighbouring names share
// the character between them ("inglés y español"), so each search restarts at the end
// of the name just found rather than after the boundary character.
func findAllWords(re *regexp.Regexp, text string) []string {
	var out []string
	for start := 0; start < len(text); {
		loc := re.FindStringSubmatchIndex(text[start:])
		if loc == nil {
			break
		}
		out = append(out, text[start+loc[2]:start+loc[3]])
		start += loc[3]
	}
	return out
}
