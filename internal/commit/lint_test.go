package commit

import (
	"strings"
	"testing"
)

func TestLint(t *testing.T) {
	long := "feat: " + strings.Repeat("word ", 20)
	cases := []struct {
		name, subject, style string
		want                 string // substring of an issue; "" means clean
	}{
		{"good conventional", "feat(api): add retry with backoff", "conventional", ""},
		{"good plain", "Add retry with backoff", "plain", ""},
		{"too long", long, "conventional", "characters"},
		{"no type", "Add retry", "conventional", "type(scope)"},
		{"bad type", "feature: add retry", "conventional", "not a valid type"},
		{"past tense", "feat: added retry", "conventional", "imperative"},
		{"gerund", "fix: fixing the build", "conventional", "imperative"},
		{"prefix in plain", "feat: add retry", "plain", "prefix"},
		{"not a verb", "feat: speed up parsing", "conventional", ""},
		{"scoped breaking", "refactor(core)!: drop the v1 api", "conventional", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(Lint(&Message{Subject: c.subject}, c.style), "; ")
			if c.want == "" && got != "" {
				t.Fatalf("unexpected issues: %s", got)
			}
			if c.want != "" && !strings.Contains(got, c.want) {
				t.Fatalf("issues %q do not mention %q", got, c.want)
			}
		})
	}
}

func TestDraftKeepsLongSubjectButFinalTruncates(t *testing.T) {
	raw := "feat: " + strings.Repeat("word ", 30)
	d, _ := DraftMessage(raw)
	if len([]rune(d.Subject)) <= MaxSubjectLength {
		t.Fatal("draft should not truncate")
	}
	f, _ := FormatCommitMessage(raw)
	if len([]rune(f.Subject)) != MaxSubjectLength {
		t.Fatal("final should truncate")
	}
}

func TestBodyKeepsBullets(t *testing.T) {
	raw := "feat: add thing\n\n- first change that is long enough to need wrapping because it keeps going and going past the limit\n- second change"
	m, _ := FormatCommitMessage(raw)
	lines := strings.Split(m.Body, "\n")
	if !strings.HasPrefix(lines[0], "- first") || !strings.HasPrefix(lines[len(lines)-1], "- second") {
		t.Fatalf("bullets lost:\n%s", m.Body)
	}
	for _, l := range lines {
		if len(l) > MaxBodyLineLength {
			t.Fatalf("line too long: %q", l)
		}
	}
}
