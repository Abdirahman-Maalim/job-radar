package classify

import (
	"fmt"
	"testing"
)

func TestCountries(t *testing.T) {
	for loc, want := range map[string]string{
		// Real locations from the scans.
		"St Cloud, MN, USA; St. Michael, MN, USA; Sartell, MN, USA": "[US]",
		"Seattle, WA, USA":                           "[US]",
		"Paris, TN, USA":                             "[US]", // not France
		"Los Angeles, CA, USA; Burbank, CA, USA":     "[US]", // CA is California
		"Remote - US":                                "[US]",
		"Nairobi (Hybrid)":                           "[KE]",
		"On-site, Chicago":                           "[US]",
		"London, United Kingdom":                     "[GB]",
		"Toronto, ON":                                "[CA]",
		"Berlin, DE":                                 "[DE]",
		"Remote - KE":                                "[KE]",
		"Manila, Philippines | Cebu":                 "[PH]",
		"Kenya or Uganda":                            "[KE UG]",
		"Lisbon; Madrid; Remote":                     "[ES PT]",
		"Washington DC, DC, USA; Baltimore, MD, USA": "[US]",
		// Formats from the second look at the data.
		"US Remote":           "[US]",
		"Remote USA":          "[US]",
		"Canada Remote":       "[CA]",
		"Costa Rica Remote":   "[CR]",
		"Remote London":       "[GB]",
		"Seattle WA":          "[US]",
		"New York NY":         "[US]",
		"Fresno CA":           "[US]", // California, not Canada
		"St. Cloud MN":        "[US]",
		"Scottsdale, Arizona": "[US]",
		"Florida":             "[US]",
		"Remote, Québec":      "[CA]",
		"Box Hill, VIC, au":   "[AU]",
		"Bern":                "[CH]",
		"Zürich":              "[CH]",
		"Rio de Janeiro, Salvador, Fortaleza, Belo Horizonte": "[BR]",
		"Vientiane, Savannakhet, Pakse":                       "[LA]",
		"Atlanta, Georgia":                                    "[US]",
		"Tbilisi, Georgia":                                    "[GE]", // the country, thanks to the city
		"Lagos, Nigeria":                                      "[NG]", // not Niger
		"Port Moresby, Papua New Guinea":                      "[PG]", // not Guinea
		"San Salvador, El Salvador":                           "[SV]",
		// Open to everyone: regions, "Remote" alone, unknown places, empty.
		"Remote - Europe, Remote, Worldwide": "[]",
		"Remote, LATAM / Latin America":      "[]", // "America" is not the US
		"Mercor HQ, 181 Fremont Street":      "[]",
		"2 Locations":                        "[]",
		"Remote":                             "[]",
		"Worldwide":                          "[]",
		"Remote, EMEA":                       "[]",
		"Anywhere":                           "[]",
		"":                                   "[]",
		"Springfield":                        "[]",
		"remote, in office twice a month":    "[]", // lower-case "in" is a word, not India
	} {
		if got := fmt.Sprint(Countries(loc)); got != want {
			t.Errorf("Countries(%q) = %s, want %s", loc, got, want)
		}
	}
}
