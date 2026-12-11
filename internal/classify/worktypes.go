package classify

import (
	"regexp"
	"sort"
)

var (
	partTimeRe  = regexp.MustCompile(`(?i)\bpart[\s_-]?time\b|\bparttime`)
	fullTimeRe  = regexp.MustCompile(`(?i)\bfull[\s_-]?time\b|\bfulltime`)
	permanentRe = regexp.MustCompile(`(?i)\bpermanent\b`)
	// "Full-or-part-time", "full or part time", "full/part time": both.
	fullOrPartRe = regexp.MustCompile(`(?i)\bfull[\s_-]*(or|/|&|and)[\s_-]*part[\s_-]?time\b`)
	freelanceRe  = regexp.MustCompile(`(?i)\b(freelance[rs]?|contract(or|ors)?|independent contractor|per[\s-]?diem|temporary|temp|1099)\b`)
)

// workTypes reads the work types (freelance, full_time, part_time) from a careers
// system's own employment type and from the title. A job may be several ("Full Time/Part
// Time"); none means it doesn't say. The vague "permanent" counts as full-time only when
// nothing says part-time, since "permanent part-time" is a real thing; an explicit
// "full time" always counts.
func workTypes(employmentType, title string) []string {
	seen := map[string]bool{}
	permanent := false
	for _, text := range []string{employmentType, title} {
		if partTimeRe.MatchString(text) {
			seen["part_time"] = true
		}
		if fullTimeRe.MatchString(text) {
			seen["full_time"] = true
		}
		if fullOrPartRe.MatchString(text) {
			seen["full_time"], seen["part_time"] = true, true
		}
		if freelanceRe.MatchString(text) {
			seen["freelance"] = true
		}
		permanent = permanent || permanentRe.MatchString(text)
	}
	// "Permanent" on its own means a full-time post; "permanent part-time" doesn't.
	if permanent && !seen["part_time"] {
		seen["full_time"] = true
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// Phrases in a description that say how the job is done, for when the title and
// location don't. Kept specific: "remote" alone appears in too many unrelated sentences.
var (
	descHybridRe = regexp.MustCompile(`(?i)\b(hybrid (role|position|schedule|work|working|model)|this role is hybrid|this position is hybrid)\b`)
	descRemoteRe = regexp.MustCompile(`(?i)\b(fully remote|100% remote|remote[- ]first|remote (role|position|opportunity|job)|work from home|work-from-home|this role is remote|this position is remote|can be done remotely|from anywhere)\b`)
	descOnsiteRe = regexp.MustCompile(`(?i)\b(on-?site (role|position)|this role is on-?site|this position is on-?site|must (be able to )?work on-?site|in-office (role|position))\b`)
)

func descriptionMode(description string) string {
	switch {
	case descHybridRe.MatchString(description):
		return "hybrid"
	case descRemoteRe.MatchString(description):
		return "remote"
	case descOnsiteRe.MatchString(description):
		return "onsite"
	}
	return "unknown"
}
