package helpers

import (
	"math"
	"testing"
)

// # Main Flux
func TestFormatUnits(t *testing.T) {
	tests := []struct {
		name          string
		amount        int64
		decimalPlaces uint8
		want          string
	}{
		{"cents", 1050, 2, "10.50"},
		{"less than one unit", 5, 2, "0.05"},
		{"exactly one unit", 100, 2, "1.00"},
		{"zero", 0, 2, "0.00"},
		{"no decimal places", 42, 0, "42"},
		{"one satoshi", 1, 8, "0.00000001"},
		{"one wei", 1, 18, "0.000000000000000001"},
		{"largest amount with 18 places", math.MaxInt64, 18, "9.223372036854775807"},
		{"largest amount with 9 places", math.MaxInt64, 9, "9223372036.854775807"},
		{"largest amount with no places", math.MaxInt64, 0, "9223372036854775807"},
		{"more places than digits of the largest amount", math.MaxInt64, 20, "0.09223372036854775807"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := FormatUnits(test.amount, test.decimalPlaces); got != test.want {
				t.Fatalf("FormatUnits(%d, %d) = %q, want %q", test.amount, test.decimalPlaces, got, test.want)
			}
		})
	}
}
