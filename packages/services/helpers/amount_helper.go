package helpers

import (
	"strconv"
	"strings"
)

// FormatUnits converts a non-negative amount in the smallest unit to units of the asset, without floats (1050 with 2 places
// is "10.50")
func FormatUnits(amount int64, decimalPlaces uint8) string {
	digits := strconv.FormatInt(amount, 10)
	places := int(decimalPlaces)
	if places == 0 {
		return digits
	}
	if missing := places + 1 - len(digits); missing > 0 {
		digits = strings.Repeat("0", missing) + digits
	}
	integerLength := len(digits) - places
	return digits[:integerLength] + "." + digits[integerLength:]
}
