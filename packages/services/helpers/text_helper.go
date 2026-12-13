package helpers

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// IsCleanText returns true when the text is valid UTF-8 and has no control characters (including NUL, tab and line
// breaks), which databases and logs do not handle safely
func IsCleanText(text string) bool {
	if !utf8.ValidString(text) {
		return false
	}
	return !strings.ContainsFunc(text, unicode.IsControl)
}

// CanonicalUUID parses an UUID in any format accepted by uuid.Parse (upper-case, braces, urn prefix, no hyphens) and
// returns it in the canonical lower-case hyphenated form, the one used to compare and to lock records
func CanonicalUUID(value string) (string, error) {
	parsed, err := uuid.Parse(value)
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}
