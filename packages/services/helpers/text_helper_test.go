package helpers

import "testing"

// # Main Flux
func TestIsCleanTextCases(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"empty text", "", true},
		{"plain text", "payment of invoice 42", true},
		{"spaces", "a  b   c", true},
		{"accents and non latin letters", "descrição 日本語 café", true},
		{"emoji", "paid 🙂", true},
		{"punctuation and symbols", "a-b_c/d\\e:f;g,h.i!j?k@l#m$n%o&p*q(r)s", true},
		{"line separator is not a control character", "a b", true},
		{"zero width space is not a control character", "a​b", true},
		{"NUL character", "a\x00b", false},
		{"only a NUL character", "\x00", false},
		{"tab", "a\tb", false},
		{"line feed", "a\nb", false},
		{"carriage return", "a\rb", false},
		{"trailing line feed", "ab\n", false},
		{"backspace", "a\bb", false},
		{"escape character", "a\x1bb", false},
		{"delete character", "a\x7fb", false},
		{"C1 control character", "a\u0085b", false},
		{"invalid UTF-8 byte", "a\xffb", false},
		{"truncated UTF-8 sequence", "ab\xe2\x82", false},
		{"overlong encoding", "a\xc0\xafb", false},
		{"encoded surrogate", "a\xed\xa0\x80b", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsCleanText(test.text); got != test.want {
				t.Fatalf("IsCleanText(%q) = %v, want %v", test.text, got, test.want)
			}
		})
	}
}

func TestCanonicalUUIDCases(t *testing.T) {
	const canonical = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"already canonical", canonical, canonical},
		{"upper-case", "AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE", canonical},
		{"mixed case", "AaAaAaAa-bBbB-CcCc-DdDd-eEeEeEeEeEeE", canonical},
		{"braces", "{AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE}", canonical},
		{"urn prefix", "urn:uuid:AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE", canonical},
		{"without hyphens", "AAAAAAAABBBBCCCCDDDDEEEEEEEEEEEE", canonical},
		{"nil UUID", "00000000-0000-0000-0000-000000000000", "00000000-0000-0000-0000-000000000000"},
		{"numeric digits only", "12345678-1234-1234-1234-123456789012", "12345678-1234-1234-1234-123456789012"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := CanonicalUUID(test.value)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != test.want {
				t.Fatalf("CanonicalUUID(%q) = %q, want %q", test.value, got, test.want)
			}
		})
	}
}

// # Failures
func TestCanonicalUUIDRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{"empty value", ""},
		{"not a UUID", "not-a-uuid"},
		{"too short", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeee"},
		{"too long", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeeee"},
		{"non hexadecimal digit", "gggggggg-bbbb-cccc-dddd-eeeeeeeeeeee"},
		{"hyphens in the wrong place", "aaaaaaaab-bbb-cccc-dddd-eeeeeeeeeeee"},
		{"unclosed braces", "{aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"},
		{"wrong urn prefix", "urn:guid:aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"},
		{"leading space", " aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"},
		{"trailing line break", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee\n"},
		{"NUL character", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee\x00"},
		{"invalid UTF-8", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeee\xff"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := CanonicalUUID(test.value)

			if err == nil {
				t.Fatalf("CanonicalUUID(%q) = %q, want an error", test.value, got)
			}
			if got != "" {
				t.Fatalf("CanonicalUUID(%q) = %q, want an empty value after a failure", test.value, got)
			}
		})
	}
}
