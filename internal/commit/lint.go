package commit

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ConventionalTypes are the types the prompt allows.
var ConventionalTypes = []string{"feat", "fix", "docs", "style", "refactor", "perf", "test", "build", "ci", "chore", "revert"}

var typePrefix = regexp.MustCompile(`^([a-z]+)(\([^)]+\))?!?: `)

// Words that look like a past-tense or -ing verb but are not one.
var notVerbs = map[string]bool{
	"need": true, "speed": true, "embed": true, "feed": true, "seed": true,
	"proceed": true, "succeed": true, "exceed": true, "bleed": true, "breed": true,
	"shed": true, "red": true, "bed": true, "thing": true, "string": true,
	"bring": true, "spring": true, "ring": true, "sing": true, "king": true,
}

// Lint reports the problems a message has against the commit guidelines in the
// system prompt: length, a valid Conventional Commits header (or none for the
// plain style), and imperative mood. The result is phrased as feedback for
// the model, so an empty slice means the message is good as it stands.
func Lint(m *Message, style string) []string {
	if m == nil || m.Subject == "" {
		return []string{"the subject line is empty"}
	}
	var issues []string
	subj := m.Subject

	if n := utf8.RuneCountInString(subj); n > MaxSubjectLength {
		issues = append(issues, fmt.Sprintf("the subject is %d characters; keep it under 50 (never over %d)", n, MaxSubjectLength))
	}

	desc := subj
	if style == "plain" {
		if IsConventional(subj) {
			issues = append(issues, `do not use a "type:" prefix; start with a capitalized imperative verb`)
		}
	} else {
		if mt := typePrefix.FindStringSubmatch(subj); mt == nil {
			issues = append(issues, `the subject must be in the form "type(scope): description"`)
		} else {
			if !contains(ConventionalTypes, mt[1]) {
				issues = append(issues, fmt.Sprintf("%q is not a valid type; use one of %s", mt[1], strings.Join(ConventionalTypes, ", ")))
			}
			desc = subj[len(mt[0]):]
		}
	}

	if w := firstWord(desc); w != "" && !isImperative(w) {
		issues = append(issues, fmt.Sprintf("use the imperative mood (%q reads as past tense or a gerund; write \"add\", not \"added\")", w))
	}
	return issues
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func firstWord(s string) string {
	f := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
	if len(f) == 0 {
		return ""
	}
	return strings.ToLower(f[0])
}

func isImperative(w string) bool {
	if notVerbs[w] || len(w) < 4 {
		return true
	}
	return !(strings.HasSuffix(w, "ed") || strings.HasSuffix(w, "ing"))
}
