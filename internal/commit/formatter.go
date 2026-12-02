package commit

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxSubjectLength is the maximum recommended length for commit subject lines
	MaxSubjectLength = 72
	// MaxBodyLineLength is the maximum recommended length for commit body lines
	MaxBodyLineLength = 72
)

// conventionalSubject matches "type(scope)!: description".
var conventionalSubject = regexp.MustCompile(`^[a-z]+(\([^)]+\))?!?: \S`)

// IsConventional reports whether a subject follows Conventional Commits.
func IsConventional(subject string) bool {
	return conventionalSubject.MatchString(subject)
}

// DetectConventional reports whether the history mostly uses Conventional
// Commits. With no history it returns true, the more informative default.
func DetectConventional(subjects []string) bool {
	if len(subjects) == 0 {
		return true
	}
	n := 0
	for _, s := range subjects {
		if IsConventional(s) {
			n++
		}
	}
	return n*2 >= len(subjects)
}

// Message represents a structured commit message
type Message struct {
	Subject string
	Body    string
}

// Format formats a commit message according to GitHub conventions
func (m *Message) Format() string {
	if m.Subject == "" {
		return ""
	}

	result := m.Subject
	if m.Body != "" {
		result += "\n\n" + m.Body
	}
	return result
}

// String returns the formatted commit message
func (m *Message) String() string {
	return m.Format()
}

// FormatCommitMessage formats a raw commit message according to GitHub conventions
func FormatCommitMessage(rawMessage string) (*Message, error) {
	return formatMessage(rawMessage, true)
}

// DraftMessage cleans a raw model reply like FormatCommitMessage but leaves an
// over-long subject intact, so Lint can see it and the model can be asked to
// shorten it rather than having it cut with an ellipsis.
func DraftMessage(rawMessage string) (*Message, error) {
	return formatMessage(rawMessage, false)
}

func formatMessage(rawMessage string, truncate bool) (*Message, error) {
	if rawMessage == "" {
		return nil, fmt.Errorf("empty commit message")
	}

	// Clean the raw message - remove code blocks and fix formatting
	cleanedMessage := cleanMessage(rawMessage)

	lines := strings.Split(strings.TrimSpace(cleanedMessage), "\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty commit message")
	}

	subject := strings.TrimSpace(lines[0])
	if subject == "" {
		return nil, fmt.Errorf("empty subject line")
	}

	// Format the subject line
	subject = formatSubject(&subject, truncate)

	var body string
	if len(lines) > 1 {
		// Extract body lines (skip empty lines after subject)
		bodyLines := make([]string, 0)
		startBodyIndex := 1

		// Skip empty lines after subject
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) != "" {
				startBodyIndex = i
				break
			}
		}

		if startBodyIndex < len(lines) {
			bodyLines = lines[startBodyIndex:]
		}

		if len(bodyLines) > 0 {
			body = formatBody(strings.Join(bodyLines, "\n"))
		}
	}

	return &Message{
		Subject: subject,
		Body:    body,
	}, nil
}

// formatSubject formats the subject line according to conventions
func formatSubject(subject *string, truncate bool) string {
	// Trim whitespace
	*subject = strings.TrimSpace(*subject)

	// Remove trailing period if present
	if strings.HasSuffix(*subject, ".") {
		*subject = strings.TrimSuffix(*subject, ".")
	}

	// Capitalize plain subjects; Conventional Commits stay lowercase ("feat: add x").
	if !IsConventional(*subject) && len(*subject) > 0 && unicode.IsLower([]rune(*subject)[0]) {
		runes := []rune(*subject)
		runes[0] = unicode.ToUpper(runes[0])
		*subject = string(runes)
	}

	// Truncate if too long (by rune, so multi-byte characters are never split)
	if r := []rune(*subject); truncate && len(r) > MaxSubjectLength {
		*subject = string(r[:MaxSubjectLength-3]) + "..."
	}

	return *subject
}

// formatBody formats the body text with proper line wrapping
func formatBody(body string) string {
	if body == "" {
		return ""
	}

	// Split into paragraphs
	paragraphs := strings.Split(strings.TrimSpace(body), "\n\n")
	formattedParagraphs := make([]string, 0, len(paragraphs))

	for _, paragraph := range paragraphs {
		if strings.TrimSpace(paragraph) == "" {
			continue
		}
		formattedParagraphs = append(formattedParagraphs, wrapParagraph(paragraph, MaxBodyLineLength))
	}

	return strings.Join(formattedParagraphs, "\n\n")
}

// wrapText wraps text to the specified line length
func wrapText(text string, maxLength int) string {
	if len(text) <= maxLength {
		return strings.TrimSpace(text)
	}

	words := strings.Fields(strings.TrimSpace(text))
	if len(words) == 0 {
		return ""
	}

	var lines []string
	var currentLine strings.Builder

	for _, word := range words {
		// If adding this word would exceed the limit, start a new line
		if currentLine.Len() > 0 && currentLine.Len()+1+len(word) > maxLength {
			lines = append(lines, currentLine.String())
			currentLine.Reset()
		}

		// Add word to current line
		if currentLine.Len() > 0 {
			currentLine.WriteString(" ")
		}
		currentLine.WriteString(word)
	}

	// Add the last line if it has content
	if currentLine.Len() > 0 {
		lines = append(lines, currentLine.String())
	}

	return strings.Join(lines, "\n")
}

// cleanMessage removes code blocks and fixes multiline formatting
func cleanMessage(message string) string {
	// Remove code block markers
	message = strings.ReplaceAll(message, "```", "")

	// Split into lines and process each, preserving paragraph structure
	lines := strings.Split(message, "\n")
	var result []string

	for i, line := range lines {
		cleaned := strings.TrimSpace(line)
		if cleaned != "" {
			result = append(result, cleaned)
		} else if i > 0 && i < len(lines)-1 {
			// Preserve empty lines between content (for paragraph separation)
			if len(result) > 0 && result[len(result)-1] != "" {
				result = append(result, "")
			}
		}
	}

	// Remove trailing empty lines
	for len(result) > 0 && result[len(result)-1] == "" {
		result = result[:len(result)-1]
	}

	return strings.Join(result, "\n")
}

// ValidateMessage validates a commit message against conventions
func ValidateMessage(msg *Message) error {
	if msg == nil {
		return fmt.Errorf("nil message")
	}

	if msg.Subject == "" {
		return fmt.Errorf("empty subject line")
	}

	if n := utf8.RuneCountInString(msg.Subject); n > MaxSubjectLength {
		return fmt.Errorf("subject line too long: %d characters (max %d)", n, MaxSubjectLength)
	}

	if strings.HasSuffix(msg.Subject, ".") {
		return fmt.Errorf("subject line should not end with a period")
	}

	// Check if subject starts with lowercase (should be capitalized)
	if !IsConventional(msg.Subject) && len(msg.Subject) > 0 && unicode.IsLower([]rune(msg.Subject)[0]) {
		return fmt.Errorf("subject line should start with a capital letter")
	}

	return nil
}

// ParseMessage parses a formatted commit message into a Message struct
func ParseMessage(formatted string) (*Message, error) {
	if formatted == "" {
		return nil, fmt.Errorf("empty commit message")
	}

	lines := strings.Split(formatted, "\n")
	subject := strings.TrimSpace(lines[0])

	if subject == "" {
		return nil, fmt.Errorf("empty subject line")
	}

	msg := &Message{Subject: subject}

	// Parse body if present
	if len(lines) > 1 {
		if len(lines) == 2 {
			// If there's exactly 2 lines, the second line is the body
			msg.Body = strings.TrimSpace(lines[1])
		} else if len(lines) > 2 {
			// If there are more than 2 lines, check if second line is blank
			if strings.TrimSpace(lines[1]) == "" {
				// Proper format with blank line
				msg.Body = strings.Join(lines[2:], "\n")
			} else {
				// No blank line, treat everything after first line as body
				msg.Body = strings.Join(lines[1:], "\n")
			}
		}
	}

	return msg, nil
}

var bulletLine = regexp.MustCompile(`^(\s*)([-*•]|\d+[.)])\s+`)

// wrapParagraph wraps prose into one flowing paragraph, but keeps a list as a
// list: each bullet stays its own line, wrapped with a hanging indent.
func wrapParagraph(p string, width int) string {
	lines := strings.Split(p, "\n")
	isList := false
	for _, l := range lines {
		if bulletLine.MatchString(l) {
			isList = true
			break
		}
	}
	if !isList {
		return wrapText(p, width)
	}

	var out []string
	for _, l := range lines {
		if m := bulletLine.FindStringSubmatch(l); m != nil {
			marker := m[2]
			if marker == "*" || marker == "•" {
				marker = "-"
			}
			text := strings.TrimSpace(l[len(m[0]):])
			wrapped := wrapText(text, width-2-len(marker))
			ls := strings.Split(wrapped, "\n")
			out = append(out, marker+" "+ls[0])
			for _, cont := range ls[1:] {
				out = append(out, strings.Repeat(" ", len(marker)+1)+cont)
			}
		} else if t := strings.TrimSpace(l); t != "" {
			// A wrapped continuation of the previous bullet.
			out = append(out, "  "+t)
		}
	}
	return strings.Join(out, "\n")
}
