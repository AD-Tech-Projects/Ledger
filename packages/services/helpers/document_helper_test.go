package helpers

import (
	"slices"
	"testing"
)

// # Main Flux
func TestNormalizeDocumentCases(t *testing.T) {
	tests := []struct {
		name     string
		document string
		want     string
	}{
		{"empty document", "", ""},
		{"only punctuation", "..-/ ,;:", ""},
		{"formatted CPF", "529.982.247-25", "52998224725"},
		{"formatted CNPJ", "11.222.333/0001-81", "11222333000181"},
		{"formatted SSN", "123-45-6789", "123456789"},
		{"formatted EIN", "12-3456789", "123456789"},
		{"already normalized", "52998224725", "52998224725"},
		{"alphanumeric CNPJ keeps the letters", "12.ABC.345/01DE-35", "12ABC34501DE35"},
		{"lowercase letters are kept as they are", "12.abc.345/01de-35", "12abc34501de35"},
		{"spaces, tabs and line breaks", " 529 982\t247\n25\r", "52998224725"},
		{"non ASCII letters are kept", "ção-1", "ção1"},
		{"non ASCII digits are kept", "١٢٣-4", "١٢٣4"},
		{"symbols and emoji are removed", "a🙂b€c_d", "abcd"},
		{"control characters are removed", "12\x0034\x1b56", "123456"},
		{"invalid UTF-8 bytes are removed", "12\xff34", "1234"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := NormalizeDocument(test.document); got != test.want {
				t.Fatalf("NormalizeDocument(%q) = %q, want %q", test.document, got, test.want)
			}
		})
	}
}

func TestIsValidCPFCases(t *testing.T) {
	tests := []struct {
		name     string
		document string
		want     bool
	}{
		{"valid CPF", "52998224725", true},
		{"valid CPF ending in zero check digit", "12345678909", true},
		{"another valid CPF", "11144477735", true},
		{"valid CPF of a person", "39053344705", true},
		{"valid alphanumeric CPF", "12ABC345602", true},
		{"wrong first check digit", "52998224735", false},
		{"wrong second check digit", "52998224726", false},
		{"both check digits wrong", "52998224700", false},
		{"repeated digits", "11111111111", false},
		{"all zeros", "00000000000", false},
		{"repeated letters", "AAAAAAAAAAA", false},
		{"empty document", "", false},
		{"ten characters", "5299822472", false},
		{"twelve characters", "529982247250", false},
		{"formatted document", "529.982.247-25", false},
		{"lowercase letters", "12abc345602", false},
		{"letters in the check digits", "5299822472A", false},
		{"alphanumeric CPF with a wrong check digit", "12ABC345603", false},
		{"non ASCII letter", "12ÇBC345602", false},
		{"leading space", " 5299822472", false},
		{"trailing line break", "5299822472\n", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsValidCPF(test.document); got != test.want {
				t.Fatalf("IsValidCPF(%q) = %v, want %v", test.document, got, test.want)
			}
		})
	}
}

func TestIsValidCNPJCases(t *testing.T) {
	tests := []struct {
		name     string
		document string
		want     bool
	}{
		{"valid numeric CNPJ", "11222333000181", true},
		{"another valid numeric CNPJ", "11444777000161", true},
		{"valid alphanumeric CNPJ", "12ABC34501DE35", true},
		{"wrong first check digit", "11222333000191", false},
		{"wrong second check digit", "11222333000182", false},
		{"alphanumeric CNPJ with a wrong check digit", "12ABC34501DE36", false},
		{"repeated digits", "11111111111111", false},
		{"all zeros", "00000000000000", false},
		{"empty document", "", false},
		{"thirteen characters", "1122233300018", false},
		{"fifteen characters", "112223330001811", false},
		{"formatted document", "11.222.333/0001-81", false},
		{"lowercase letters", "12abc34501de35", false},
		{"letters in the check digits", "12ABC34501DE3A", false},
		{"non ASCII letter", "12ÇBC34501DE35", false},
		{"a CPF", "52998224725", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsValidCNPJ(test.document); got != test.want {
				t.Fatalf("IsValidCNPJ(%q) = %v, want %v", test.document, got, test.want)
			}
		})
	}
}

func TestIsValidSSNCases(t *testing.T) {
	tests := []struct {
		name     string
		document string
		want     bool
	}{
		{"valid SSN", "123456789", true},
		{"smallest valid area", "001010001", true},
		{"area just below 666", "665456789", true},
		{"area just above 666", "667456789", true},
		{"largest valid area", "899456789", true},
		{"smallest valid group", "123016789", true},
		{"smallest valid serial", "123450001", true},
		{"area 000", "000456789", false},
		{"area 666", "666456789", false},
		{"area 900 (ITIN)", "900456789", false},
		{"area 999 (ITIN)", "999456789", false},
		{"group 00", "123006789", false},
		{"serial 0000", "123450000", false},
		{"eight digits", "12345678", false},
		{"ten digits", "1234567890", false},
		{"empty document", "", false},
		{"formatted document", "123-45-6789", false},
		{"letters", "12345678A", false},
		{"non ASCII digits", "١٢٣٤٥٦٧٨٩", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsValidSSN(test.document); got != test.want {
				t.Fatalf("IsValidSSN(%q) = %v, want %v", test.document, got, test.want)
			}
		})
	}
}

func TestIsValidEINCases(t *testing.T) {
	tests := []struct {
		name     string
		document string
		want     bool
	}{
		{"valid EIN", "123456789", true},
		{"smallest valid EIN", "000000001", true},
		{"largest EIN", "999999999", true},
		{"all zeros", "000000000", false},
		{"eight digits", "12345678", false},
		{"ten digits", "1234567890", false},
		{"empty document", "", false},
		{"formatted document", "12-3456789", false},
		{"letters", "12345678A", false},
		{"non ASCII digits", "١٢٣٤٥٦٧٨٩", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := IsValidEIN(test.document); got != test.want {
				t.Fatalf("IsValidEIN(%q) = %v, want %v", test.document, got, test.want)
			}
		})
	}
}

func TestMod11CheckDigitCases(t *testing.T) {
	tests := []struct {
		name    string
		values  []int
		weights []int
		want    int
	}{
		{"remainder zero gives zero", []int{1}, []int{11}, 0},
		{"remainder one gives zero", []int{1}, []int{12}, 0},
		{"remainder two gives nine", []int{1}, []int{2}, 9},
		{"remainder ten gives one", []int{1}, []int{10}, 1},
		{"weighted sum of several values", []int{5, 2, 9}, []int{3, 2, 1}, 11 - (5*3+2*2+9*1)%11},
		{"no values", nil, nil, 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mod11CheckDigit(test.values, test.weights); got != test.want {
				t.Fatalf("mod11CheckDigit(%v, %v) = %d, want %d", test.values, test.weights, got, test.want)
			}
		})
	}
}

func TestDocumentValuesCases(t *testing.T) {
	tests := []struct {
		document string
		want     []int
	}{
		{"", []int{}},
		{"0", []int{0}},
		{"09", []int{0, 9}},
		{"A1", []int{17, 1}},
		{"Z", []int{42}},
	}

	for _, test := range tests {
		t.Run(test.document, func(t *testing.T) {
			if got := documentValues(test.document); !slices.Equal(got, test.want) {
				t.Fatalf("documentValues(%q) = %v, want %v", test.document, got, test.want)
			}
		})
	}
}

func TestCharacterClassCases(t *testing.T) {
	tests := []struct {
		value                  string
		wantDigits             bool
		wantUpperAlphanumeric  bool
		wantSingleRepeatedChar bool
	}{
		{"", false, false, false},
		{"0", true, true, true},
		{"0123456789", true, true, false},
		{"1111", true, true, true},
		{"11112", true, true, false},
		{"AAAA", false, true, true},
		{"A1B2", false, true, false},
		{"a", false, false, true},
		{"aA", false, false, false},
		{"12 3", false, false, false},
		{"12-3", false, false, false},
		{"١٢", false, false, false},
	}

	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			if got := isDigits(test.value); got != test.wantDigits {
				t.Fatalf("isDigits(%q) = %v, want %v", test.value, got, test.wantDigits)
			}
			if got := isUpperAlphanumeric(test.value); got != test.wantUpperAlphanumeric {
				t.Fatalf("isUpperAlphanumeric(%q) = %v, want %v", test.value, got, test.wantUpperAlphanumeric)
			}
			if got := hasSingleRepeatedCharacter(test.value); got != test.wantSingleRepeatedChar {
				t.Fatalf("hasSingleRepeatedCharacter(%q) = %v, want %v", test.value, got, test.wantSingleRepeatedChar)
			}
		})
	}
}
