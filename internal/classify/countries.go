package classify

import (
	"regexp"
	"sort"
	"strings"
)

// countryNames maps how countries are written in job locations to ISO 3166 codes.
// Matching ignores case. Regions ("EMEA", "Worldwide", "Remote") deliberately map to
// nothing: a job open to a whole region must not be narrowed to one country.
var countryNames = map[string]string{
	"united states": "US", "united states of america": "US", "us": "US", "usa": "US", "u.s.": "US", "u.s.a.": "US",
	"united kingdom": "GB", "uk": "GB", "u.k.": "GB", "great britain": "GB", "britain": "GB",
	"england": "GB", "scotland": "GB", "wales": "GB", "northern ireland": "GB",
	"canada": "CA", "mexico": "MX", "méxico": "MX", "brazil": "BR", "brasil": "BR", "argentina": "AR",
	"chile": "CL", "colombia": "CO", "peru": "PE", "perú": "PE", "ecuador": "EC", "venezuela": "VE",
	"uruguay": "UY", "paraguay": "PY", "bolivia": "BO", "costa rica": "CR", "panama": "PA", "panamá": "PA",
	"guatemala": "GT", "honduras": "HN", "el salvador": "SV", "nicaragua": "NI", "dominican republic": "DO",
	"puerto rico": "PR", "jamaica": "JM", "haiti": "HT", "cuba": "CU", "trinidad and tobago": "TT",
	"ireland": "IE", "france": "FR", "germany": "DE", "deutschland": "DE", "spain": "ES", "españa": "ES",
	"portugal": "PT", "italy": "IT", "italia": "IT", "netherlands": "NL", "the netherlands": "NL", "holland": "NL",
	"belgium": "BE", "luxembourg": "LU", "switzerland": "CH", "austria": "AT", "denmark": "DK",
	"sweden": "SE", "norway": "NO", "finland": "FI", "iceland": "IS", "estonia": "EE", "latvia": "LV",
	"lithuania": "LT", "poland": "PL", "czech republic": "CZ", "czechia": "CZ", "slovakia": "SK",
	"hungary": "HU", "romania": "RO", "bulgaria": "BG", "greece": "GR", "cyprus": "CY", "malta": "MT",
	"croatia": "HR", "slovenia": "SI", "serbia": "RS", "bosnia and herzegovina": "BA", "montenegro": "ME",
	"north macedonia": "MK", "albania": "AL", "kosovo": "XK", "moldova": "MD", "ukraine": "UA",
	"belarus": "BY", "russia": "RU", // "Georgia" is far more often the US state: see usStateNames. "armenia": "AM", "azerbaijan": "AZ", "turkey": "TR",
	"türkiye": "TR", "turkiye": "TR", "israel": "IL", "lebanon": "LB", "jordan": "JO", "syria": "SY",
	"iraq": "IQ", "iran": "IR", "saudi arabia": "SA", "ksa": "SA", "united arab emirates": "AE", "uae": "AE",
	"qatar": "QA", "kuwait": "KW", "bahrain": "BH", "oman": "OM", "yemen": "YE", "egypt": "EG",
	"morocco": "MA", "algeria": "DZ", "tunisia": "TN", "libya": "LY", "sudan": "SD", "south sudan": "SS",
	"ethiopia": "ET", "eritrea": "ER", "djibouti": "DJ", "somalia": "SO", "somaliland": "SO", "kenya": "KE",
	"uganda": "UG", "tanzania": "TZ", "rwanda": "RW", "burundi": "BI", "democratic republic of the congo": "CD",
	"drc": "CD", "congo": "CG", "nigeria": "NG", "ghana": "GH", "senegal": "SN", "ivory coast": "CI",
	"côte d'ivoire": "CI", "cote d'ivoire": "CI", "cameroon": "CM", "mali": "ML", "niger": "NE",
	"burkina faso": "BF", "guinea": "GN", "sierra leone": "SL", "liberia": "LR", "gambia": "GM", "togo": "TG",
	"benin": "BJ", "gabon": "GA", "angola": "AO", "zambia": "ZM", "zimbabwe": "ZW", "malawi": "MW",
	"mozambique": "MZ", "madagascar": "MG", "mauritius": "MU", "namibia": "NA", "botswana": "BW",
	"south africa": "ZA", "lesotho": "LS", "eswatini": "SZ", "afghanistan": "AF", "pakistan": "PK",
	"india": "IN", "bangladesh": "BD", "sri lanka": "LK", "nepal": "NP", "bhutan": "BT", "maldives": "MV",
	"myanmar": "MM", "thailand": "TH", "vietnam": "VN", "viet nam": "VN", "cambodia": "KH", "laos": "LA",
	"malaysia": "MY", "singapore": "SG", "indonesia": "ID", "philippines": "PH", "china": "CN",
	"hong kong": "HK", "taiwan": "TW", "japan": "JP", "south korea": "KR", "korea": "KR", "mongolia": "MN",
	"kazakhstan": "KZ", "uzbekistan": "UZ", "kyrgyzstan": "KG", "tajikistan": "TJ", "turkmenistan": "TM",
	"australia": "AU", "new zealand": "NZ", "fiji": "FJ", "papua new guinea": "PG",
}

// cityCountries covers big cities that job posts often name without a country.
// A country named in the same place always wins, so "Paris, TN, USA" is the US.
var cityCountries = map[string]string{
	"nairobi": "KE", "mombasa": "KE", "kisumu": "KE", "kampala": "UG", "dar es salaam": "TZ", "kigali": "RW",
	"addis ababa": "ET", "mogadishu": "SO", "hargeisa": "SO", "lagos": "NG", "abuja": "NG", "accra": "GH",
	"johannesburg": "ZA", "cape town": "ZA", "durban": "ZA", "cairo": "EG", "casablanca": "MA", "dakar": "SN",
	"london": "GB", "manchester": "GB", "edinburgh": "GB", "dublin": "IE", "paris": "FR", "berlin": "DE",
	"munich": "DE", "hamburg": "DE", "madrid": "ES", "barcelona": "ES", "lisbon": "PT", "rome": "IT",
	"milan": "IT", "amsterdam": "NL", "brussels": "BE", "zurich": "CH", "geneva": "CH", "vienna": "AT",
	"copenhagen": "DK", "stockholm": "SE", "oslo": "NO", "helsinki": "FI", "warsaw": "PL", "krakow": "PL",
	"kraków": "PL", "prague": "CZ", "budapest": "HU", "bucharest": "RO", "sofia": "BG", "athens": "GR",
	"istanbul": "TR", "dubai": "AE", "abu dhabi": "AE", "riyadh": "SA", "doha": "QA", "mumbai": "IN",
	"bangalore": "IN", "bengaluru": "IN", "new delhi": "IN", "delhi": "IN", "hyderabad": "IN", "chennai": "IN",
	"manila": "PH", "cebu": "PH", "jakarta": "ID", "kuala lumpur": "MY", "bangkok": "TH", "ho chi minh city": "VN",
	"hanoi": "VN", "tokyo": "JP", "seoul": "KR", "beijing": "CN", "shanghai": "CN", "shenzhen": "CN",
	"taipei": "TW", "toronto": "CA", "montreal": "CA", "montréal": "CA", "vancouver": "CA", "ottawa": "CA",
	"mexico city": "MX", "bogotá": "CO", "bogota": "CO", "buenos aires": "AR", "são paulo": "BR",
	"sao paulo": "BR", "santiago": "CL", "lima": "PE", "sydney": "AU", "melbourne": "AU", "auckland": "NZ",
	"new york": "US", "new york city": "US", "nyc": "US", "los angeles": "US", "chicago": "US",
	"san francisco": "US", "seattle": "US", "boston": "US", "miami": "US", "houston": "US", "dallas": "US",
	"atlanta": "US", "salt lake city": "US", "washington dc": "US", "washington, d.c.": "US",
	"bern": "CH", "zürich": "CH", "basel": "CH", "lausanne": "CH", "tbilisi": "GE",
	"rio de janeiro": "BR", "recife": "BR", "fortaleza": "BR", "belo horizonte": "BR", "manaus": "BR",
	"curitiba": "BR", "porto alegre": "BR", "belém": "BR", "goiânia": "BR", "campinas": "BR",
	"vientiane": "LA", "luang prabang": "LA", "phnom penh": "KH", "yangon": "MM", "kathmandu": "NP",
	"dhaka": "BD", "karachi": "PK", "lahore": "PK", "islamabad": "PK", "colombo": "LK", "kyiv": "UA",
	"kiev": "UA", "cluj-napoca": "RO", "porto": "PT", "valencia": "ES", "seville": "ES", "frankfurt": "DE",
	"cologne": "DE", "stuttgart": "DE", "rotterdam": "NL", "the hague": "NL", "antwerp": "BE",
	"lyon": "FR", "marseille": "FR", "toulouse": "FR", "glasgow": "GB", "birmingham": "GB", "leeds": "GB",
	"bristol": "GB", "cork": "IE", "brisbane": "AU", "perth": "AU", "adelaide": "AU", "calgary": "CA",
	"edmonton": "CA", "guadalajara": "MX", "monterrey": "MX", "medellín": "CO", "medellin": "CO",
	"quito": "EC", "san josé": "CR", "san jose, costa rica": "CR", "amman": "JO", "beirut": "LB",
	"tel aviv": "IL", "jerusalem": "IL", "baghdad": "IQ", "erbil": "IQ", "tehran": "IR", "kabul": "AF",
	"tunis": "TN", "algiers": "DZ", "rabat": "MA", "khartoum": "SD", "juba": "SS", "asmara": "ER",
	"djibouti city": "DJ", "kinshasa": "CD", "lusaka": "ZM", "harare": "ZW", "lilongwe": "MW",
	"maputo": "MZ", "windhoek": "NA", "gaborone": "BW", "pretoria": "ZA", "abidjan": "CI", "douala": "CM",
	"yaoundé": "CM", "bamako": "ML", "freetown": "SL", "monrovia": "LR", "kumasi": "GH", "ibadan": "NG",
	"port harcourt": "NG", "kano": "NG", "arusha": "TZ", "dodoma": "TZ", "zanzibar": "TZ", "eldoret": "KE",
	"nakuru": "KE", "garissa": "KE", "bujumbura": "BI", "goma": "CD",
}

// ambiguousRegions are state names that are also a country or a common place elsewhere.
var ambiguousRegions = map[string]bool{"georgia": true, "victoria": true, "washington": true}

// Full names of US states and Canadian provinces, for locations such as "Scottsdale,
// Arizona" or "Remote, Québec". Some names are also cities or countries elsewhere
// (Georgia, Washington); in job posts they almost always mean the state.
var regionNames = map[string]string{
	"alabama": "US", "alaska": "US", "arizona": "US", "arkansas": "US", "california": "US",
	"colorado": "US", "connecticut": "US", "delaware": "US", "florida": "US", "georgia": "US",
	"hawaii": "US", "idaho": "US", "illinois": "US", "indiana": "US", "iowa": "US", "kansas": "US",
	"kentucky": "US", "louisiana": "US", "maine": "US", "maryland": "US", "massachusetts": "US",
	"michigan": "US", "minnesota": "US", "mississippi": "US", "missouri": "US", "montana": "US",
	"nebraska": "US", "nevada": "US", "new hampshire": "US", "new jersey": "US", "new mexico": "US",
	"north carolina": "US", "north dakota": "US", "ohio": "US", "oklahoma": "US", "oregon": "US",
	"pennsylvania": "US", "rhode island": "US", "south carolina": "US", "south dakota": "US",
	"tennessee": "US", "texas": "US", "utah": "US", "vermont": "US", "virginia": "US",
	"washington": "US", "west virginia": "US", "wisconsin": "US", "wyoming": "US",
	"alberta": "CA", "british columbia": "CA", "manitoba": "CA", "new brunswick": "CA",
	"newfoundland": "CA", "nova scotia": "CA", "ontario": "CA", "prince edward island": "CA",
	"quebec": "CA", "québec": "CA", "saskatchewan": "CA",
	"new south wales": "AU", "victoria": "AU", "queensland": "AU", "tasmania": "AU",
	// Australian state codes; the 2-letter ones (WA, SA, NT) clash with US states, so only these.
	"nsw": "AU", "vic": "AU", "qld": "AU", "tas": "AU", "act": "AU",
}

// usStates and caProvinces are the codes that follow a city ("Seattle, WA"). They are
// checked before country codes because some clash: CA is California here, not Canada.
var (
	usStates    = set("AL AK AZ AR CA CO CT DE DC FL GA HI ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY PR")
	caProvinces = set("AB BC MB NB NL NS NT NU ON PE QC SK YT")
	// isoCodes are the codes accepted when written alone ("Remote - KE", "Berlin, DE").
	isoCodes = func() map[string]bool {
		m := map[string]bool{"GB": true}
		for _, c := range countryNames {
			m[c] = true
		}
		return m
	}()
	placeSplitRe = regexp.MustCompile(`[;|/]|\bor\b|\band\b`)
	// Names found as whole words inside a part, as in "US Remote" or "Remote London";
	// longest names first, so "Papua New Guinea" isn't read as "Guinea".
	countryWordRe = wordsRe(countryNames)
	regionWordRe  = wordsRe(regionNames)
	cityWordRe    = wordsRe(cityCountries)
	partSplitRe   = regexp.MustCompile(`[,()\-–—:]`)
)

// wordsRe matches any key of m as a whole word, ignoring case. Letters on either side
// (including accented ones) end a match, so "Niger" never matches inside "Nigeria".
func wordsRe(m map[string]string) *regexp.Regexp {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, regexp.QuoteMeta(n))
	}
	sort.Slice(names, func(i, j int) bool {
		if len(names[i]) != len(names[j]) {
			return len(names[i]) > len(names[j])
		}
		return names[i] < names[j]
	})
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])(` + strings.Join(names, "|") + `)(?:$|[^\p{L}\p{N}])`)
}

func findWord(re *regexp.Regexp, m map[string]string, text string) string {
	if sub := re.FindStringSubmatch(text); sub != nil {
		return m[strings.ToLower(sub[1])]
	}
	return ""
}

func set(codes string) map[string]bool {
	m := map[string]bool{}
	for _, c := range strings.Fields(codes) {
		m[c] = true
	}
	return m
}

// Countries returns the sorted ISO country codes a job location names, or none when
// the location is a region, "Remote" alone, or not recognised. "None" means "not
// limited to a known country", and matching treats it as open to everyone.
func Countries(location string) []string {
	seen := map[string]bool{}
	for _, place := range placeSplitRe.Split(location, -1) {
		if c := placeCountry(place); c != "" {
			seen[c] = true
		}
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// placeCountry reads one place, such as "Seattle, WA, USA", "US Remote" or "Nairobi (Hybrid)".
func placeCountry(place string) string {
	var parts []string
	for _, p := range partSplitRe.Split(place, -1) {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	// 1. A country named outright, alone or as a word ("US Remote", "Costa Rica Remote").
	for _, p := range parts {
		if c := findWord(countryWordRe, countryNames, p); c != "" {
			return c
		}
	}
	// 2. A state or province code after a city: "Seattle, WA" or "Seattle WA". A known
	// city whose own country has that code wins: "Berlin, DE" is Germany, not Delaware.
	for i, p := range parts {
		code, city := "", ""
		if f := strings.Fields(p); len(f) > 1 {
			code, city = f[len(f)-1], strings.Join(f[:len(f)-1], " ") // "Seattle WA"
		} else if i > 0 {
			code, city = p, parts[0] // "Seattle, WA"
		}
		if len(code) != 2 || strings.ToUpper(code) != code {
			continue
		}
		if cityCountries[strings.ToLower(city)] == code {
			return code
		}
		if usStates[code] {
			return "US"
		}
		if caProvinces[code] {
			return "CA"
		}
	}
	// 3. A state or province by name ("Scottsdale, Arizona", "Remote, Québec", "VIC").
	// A few of these names are also countries or places elsewhere; there a known city in
	// the same place decides: "Tbilisi, Georgia" is the country, "Atlanta, Georgia" the state.
	for _, p := range parts {
		sub := regionWordRe.FindStringSubmatch(p)
		if sub == nil {
			continue
		}
		name := strings.ToLower(sub[1])
		if ambiguousRegions[name] {
			for _, q := range parts {
				if c := findWord(cityWordRe, cityCountries, q); c != "" {
					return c
				}
			}
		}
		return regionNames[name]
	}
	// 4. A country code written alone ("Remote - KE", "Berlin, DE"); upper case only,
	// so ordinary words never count.
	for _, p := range parts {
		if len(p) == 2 && isoCodes[p] {
			return p
		}
	}
	// 5. A well-known city, alone or as a word ("Remote London").
	for _, p := range parts {
		if c := findWord(cityWordRe, cityCountries, p); c != "" {
			return c
		}
	}
	return ""
}
