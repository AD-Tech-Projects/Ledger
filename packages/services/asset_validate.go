package services

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/services/helpers"
)

var ErrInvalidAsset = errors.New("invalid asset")

type assetValidationError struct {
	message string
}

func (e *assetValidationError) Error() string {
	return "AssetValidationError:" + e.message
}

func (e *assetValidationError) Unwrap() error {
	return ErrInvalidAsset
}

const (
	maxAssetCodeLength    = 10 // longest ticker accepted
	maxAssetDecimalPlaces = 9  // amounts are int64, so 9 places allow about 9.22 billion units per wallet
	// maxHighPrecisionDecimalPlaces is the most places an int64 supports: one unit with 19 places would already overflow
	maxHighPrecisionDecimalPlaces = 18
)

// highPrecisionAssets may have more than maxAssetDecimalPlaces
// NOTE - with 18 places a wallet holds at most about 9.22 units, which is only acceptable for assets of high unit value. Tokens of
// low unit value with 18 places on their network (e.g. SHIB) must be registered with fewer places
var highPrecisionAssets = map[domain.AssetCode]bool{
	domain.ASSET_ETH: true,
}

func maxDecimalPlacesOf(code domain.AssetCode) uint8 {
	if highPrecisionAssets[code] {
		return maxHighPrecisionDecimalPlaces
	}
	return maxAssetDecimalPlaces
}

// normalizeAsset returns a copy of the asset with the name trimmed and the code trimmed and in upper-case
func normalizeAsset(asset *domain.Asset) *domain.Asset {
	normalized := *asset
	normalized.Name = strings.TrimSpace(asset.Name)
	normalized.Code = domain.AssetCode(strings.ToUpper(strings.TrimSpace(string(asset.Code))))
	return &normalized
}

var assetCodePattern = regexp.MustCompile(`^[A-Z0-9]+$`)

func isValidAssetCode(code domain.AssetCode) bool {
	return len(code) <= maxAssetCodeLength && assetCodePattern.MatchString(string(code))
}

// validateAsset checks an asset (already normalized): name, type, status, code ([A-Z0-9]+ up to maxAssetCodeLength
// characters) and decimal places (0 to the limit of the asset, see maxDecimalPlacesOf)
func validateAsset(asset *domain.Asset) error {
	if asset == nil {
		return &assetValidationError{message: "asset is required"}
	}
	if strings.TrimSpace(asset.Name) == "" {
		return &assetValidationError{message: "asset name is required"}
	}
	if !helpers.IsCleanText(asset.Name) {
		return &assetValidationError{message: "asset name must not have control characters or invalid UTF-8"}
	}

	isKnownType := asset.Type == domain.ASSET_FIAT || asset.Type == domain.ASSET_CRYPTO || asset.Type == domain.ASSET_UNBACKED
	if !isKnownType {
		return &assetValidationError{message: fmt.Sprintf("asset type %q is invalid", asset.Type)}
	}
	if asset.Status != domain.ASSET_ACTIVE && asset.Status != domain.ASSET_INACTIVE {
		return &assetValidationError{message: fmt.Sprintf("asset status %q is invalid", asset.Status)}
	}

	if asset.Code == "" {
		return &assetValidationError{message: "asset code is required"}
	}
	if !isValidAssetCode(asset.Code) {
		return &assetValidationError{message: fmt.Sprintf(
			"asset code must have only upper-case letters and digits, up to %d characters", maxAssetCodeLength)}
	}

	if maxPlaces := maxDecimalPlacesOf(asset.Code); asset.DecimalPlaces > maxPlaces {
		return &assetValidationError{message: fmt.Sprintf(
			"decimal places of asset %s must be between 0 and %d: with %d places a wallet could not hold enough units (amounts are limited to %d in the smallest unit)",
			asset.Code, maxPlaces, asset.DecimalPlaces, int64(math.MaxInt64))}
	}

	return nil
}

// validateActiveAsset rejects the use of assets that are no longer supported
func validateActiveAsset(asset *domain.Asset) error {
	if asset == nil {
		return &assetValidationError{message: "asset is required"}
	}
	if asset.Status != domain.ASSET_ACTIVE {
		return &assetValidationError{message: fmt.Sprintf("asset %s is not active", asset.Code)}
	}

	return nil
}
