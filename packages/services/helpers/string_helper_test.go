package helpers

import "testing"

// # Main Flux
func TestIsNotEmptyCases(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"empty text", "", false},
		{"one character", "a", true},
		{"text", "document", true},
		{"only a space counts as not empty", " ", true},
		{"only a NUL character counts as not empty", "\x00", true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsNotEmpty(test.text); got != test.want {
				t.Fatalf("IsNotEmpty(%q) = %v, want %v", test.text, got, test.want)
			}
		})
	}
}
