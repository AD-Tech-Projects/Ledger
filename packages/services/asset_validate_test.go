package services

import (
	"errors"
	"testing"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

// # Main Flux
func TestNormalizeAssetCases(t *testing.T) {
	tests := []struct {
		name     string
		asset    domain.Asset
		wantName string
		wantCode domain.AssetCode
	}{
		{"already normalized", domain.Asset{Name: "Brazilian Real", Code: "BRL"}, "Brazilian Real", "BRL"},
		{"lowercase code", domain.Asset{Name: "Bitcoin", Code: "btc"}, "Bitcoin", "BTC"},
		{"mixed case code", domain.Asset{Name: "Tether", Code: "UsDt"}, "Tether", "USDT"},
		{"name and code with surrounding spaces", domain.Asset{Name: "  Euro \t", Code: "\n eur  "}, "Euro", "EUR"},
		{"inner spaces are kept", domain.Asset{Name: "  US   Dollar ", Code: " u s d "}, "US   Dollar", "U S D"},
		{"empty name and code", domain.Asset{}, "", ""},
		{"blank name and code", domain.Asset{Name: "   ", Code: "\t"}, "", ""},
		{"non ASCII letters are upper-cased", domain.Asset{Name: "Pontos", Code: "pontoç"}, "Pontos", "PONTOÇ"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := test.asset
			asset.ID, asset.Type, asset.Status, asset.DecimalPlaces = "id", domain.ASSET_CRYPTO, domain.ASSET_INACTIVE, 8
			original := asset

			normalized := normalizeAsset(&asset)

			if normalized == &asset {
				t.Fatal("normalizeAsset must return a copy")
			}
			if normalized.Name != test.wantName || normalized.Code != test.wantCode {
				t.Fatalf("normalized name/code = %q/%q, want %q/%q", normalized.Name, normalized.Code, test.wantName, test.wantCode)
			}
			if normalized.ID != "id" || normalized.Type != domain.ASSET_CRYPTO || normalized.Status != domain.ASSET_INACTIVE || normalized.DecimalPlaces != 8 {
				t.Fatalf("the other fields must be kept, got %+v", *normalized)
			}
			if asset != original {
				t.Fatalf("the received asset changed: got %+v, want %+v", asset, original)
			}
		})
	}
}

func TestValidateAssetCases(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domain.Asset)
	}{
		{"fiat asset", nil},
		{"asset with the most decimal places", func(a *domain.Asset) { a.DecimalPlaces = 9 }},
		{"high precision asset with the most decimal places", func(a *domain.Asset) {
			a.Type, a.Code, a.Name, a.DecimalPlaces = domain.ASSET_CRYPTO, "ETH", "Ethereum", 18
		}},
		{"high precision asset with few decimal places", func(a *domain.Asset) {
			a.Type, a.Code, a.Name, a.DecimalPlaces = domain.ASSET_CRYPTO, "ETH", "Ethereum", 9
		}},
		{"unbacked asset with no decimal places", func(a *domain.Asset) {
			a.Type, a.Code, a.Name, a.DecimalPlaces = domain.ASSET_UNBACKED, "POINTS", "Points", 0
		}},
		{"inactive asset", func(a *domain.Asset) { a.Status = domain.ASSET_INACTIVE }},
		{"code of one character", func(a *domain.Asset) { a.Code = "X" }},
		{"code of the longest size", func(a *domain.Asset) { a.Code = "ABCDEFGHIJ" }},
		{"code with digits", func(a *domain.Asset) { a.Code = "USD2" }},
		{"code with only digits", func(a *domain.Asset) { a.Code = "1234" }},
		{"name with accents and non latin letters", func(a *domain.Asset) { a.Name = "Real Brasileiro ação 日本" }},
		{"name with spaces inside", func(a *domain.Asset) { a.Name = "Brazilian  Real" }},
		{"one decimal place", func(a *domain.Asset) { a.DecimalPlaces = 1 }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := newTestAsset()
			if test.change != nil {
				test.change(asset)
			}
			want := *asset

			if err := validateAsset(asset); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if *asset != want {
				t.Fatalf("asset changed: got %+v, want %+v", *asset, want)
			}
		})
	}
}

func TestNormalizeAssetMakesAssetValid(t *testing.T) {
	asset := &domain.Asset{Name: "  Bitcoin ", Type: domain.ASSET_CRYPTO, Status: domain.ASSET_ACTIVE, Code: " btc ", DecimalPlaces: 8}

	if err := validateAsset(asset); !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("an asset that was not normalized must be rejected, got %v", err)
	}
	if err := validateAsset(normalizeAsset(asset)); err != nil {
		t.Fatalf("unexpected error after normalizing: %v", err)
	}
}

func TestIsValidAssetCodeCases(t *testing.T) {
	tests := []struct {
		code domain.AssetCode
		want bool
	}{
		{"BRL", true},
		{"A", true},
		{"0", true},
		{"ABCDEFGHIJ", true},
		{"ABCDEFGHIJK", false},
		{"", false},
		{"brl", false},
		{"Brl", false},
		{"BR L", false},
		{"BRL ", false},
		{"BR-L", false},
		{"BR_L", false},
		{"BRL\n", false},
		{"BRÇ", false},
		{"日本", false},
	}

	for _, test := range tests {
		t.Run(string(test.code), func(t *testing.T) {
			if got := isValidAssetCode(test.code); got != test.want {
				t.Fatalf("isValidAssetCode(%q) = %v, want %v", test.code, got, test.want)
			}
		})
	}
}

// # Failures
func TestValidateAssetRejectsInvalidAssets(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domain.Asset)
	}{
		{"empty name", func(a *domain.Asset) { a.Name = "" }},
		{"blank name", func(a *domain.Asset) { a.Name = " \t " }},
		{"name with a NUL character", func(a *domain.Asset) { a.Name = "Real\x00" }},
		{"name with a line break", func(a *domain.Asset) { a.Name = "Real\nBrasileiro" }},
		{"name with a tab", func(a *domain.Asset) { a.Name = "Real\tBrasileiro" }},
		{"name with invalid UTF-8", func(a *domain.Asset) { a.Name = "Real\xff" }},
		{"empty type", func(a *domain.Asset) { a.Type = "" }},
		{"unknown type", func(a *domain.Asset) { a.Type = "COMMODITY" }},
		{"lowercase type", func(a *domain.Asset) { a.Type = "fiat" }},
		{"empty status", func(a *domain.Asset) { a.Status = "" }},
		{"unknown status", func(a *domain.Asset) { a.Status = "DELISTED" }},
		{"lowercase status", func(a *domain.Asset) { a.Status = "active" }},
		{"empty code", func(a *domain.Asset) { a.Code = "" }},
		{"lowercase code", func(a *domain.Asset) { a.Code = "brl" }},
		{"code longer than the limit", func(a *domain.Asset) { a.Code = "ABCDEFGHIJK" }},
		{"code with a space", func(a *domain.Asset) { a.Code = "B RL" }},
		{"code with a hyphen", func(a *domain.Asset) { a.Code = "BR-L" }},
		{"code with a non ASCII letter", func(a *domain.Asset) { a.Code = "BRÇ" }},
		{"code with a line break", func(a *domain.Asset) { a.Code = "BRL\n" }},
		{"more decimal places than supported", func(a *domain.Asset) { a.DecimalPlaces = 10 }},
		{"token of low unit value with 18 decimal places", func(a *domain.Asset) {
			a.Type, a.Code, a.Name, a.DecimalPlaces = domain.ASSET_CRYPTO, "SHIB", "Shiba Inu", 18
		}},
		{"high precision asset with more decimal places than int64 supports", func(a *domain.Asset) {
			a.Type, a.Code, a.Name, a.DecimalPlaces = domain.ASSET_CRYPTO, "ETH", "Ethereum", 19
		}},
		{"largest decimal places value", func(a *domain.Asset) { a.DecimalPlaces = 255 }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := newTestAsset()
			test.change(asset)
			want := *asset

			err := validateAsset(asset)

			var validationErr *assetValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidAsset) {
				t.Fatalf("expected asset validation error, got %v", err)
			}
			if *asset != want {
				t.Fatalf("asset changed: got %+v, want %+v", *asset, want)
			}
		})
	}
}

func TestValidateAssetRejectsNilAsset(t *testing.T) {
	err := validateAsset(nil)

	var validationErr *assetValidationError
	if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidAsset) {
		t.Fatalf("expected asset validation error, got %v", err)
	}
}

func TestAssetValidationErrorMessageAndSentinel(t *testing.T) {
	err := &assetValidationError{message: "reason"}

	if got := err.Error(); got != "AssetValidationError:reason" {
		t.Fatalf("Error() = %q, want %q", got, "AssetValidationError:reason")
	}
	if !errors.Is(err, ErrInvalidAsset) || err.Unwrap() != ErrInvalidAsset {
		t.Fatalf("expected the error to wrap ErrInvalidAsset, got %v", err.Unwrap())
	}
}

// helpers
func newTestAsset() *domain.Asset {
	return &domain.Asset{
		ID:            "11111111-1111-1111-1111-111111111111",
		Name:          "Brazilian Real",
		Type:          domain.ASSET_FIAT,
		Status:        domain.ASSET_ACTIVE,
		Code:          domain.ASSET_BRL,
		DecimalPlaces: 2,
	}
}
