package services

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/services/helpers"
)

var ErrInvalidAccount = errors.New("invalid external account")

type accountValidationError struct {
	message string
}

func (e *accountValidationError) Error() string {
	return "AccountValidationError:" + e.message
}

func (e *accountValidationError) Unwrap() error {
	return ErrInvalidAccount
}

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// validateAccount checks an external account: its owner, its country and the fields of its kind. A BANK account needs
// the currency and the account number or IBAN, a CRYPTO account needs the network and the address, and neither kind
// accepts the fields of the other.
func validateAccount(account *domain.Account) error {
	if account == nil {
		return &accountValidationError{message: "external account is required"}
	}
	if _, err := uuid.Parse(account.OwnerID); err != nil {
		return &accountValidationError{message: "owner id must be a valid UUID"}
	}
	isKnownCountry := account.CountryCode == domain.COUNTRY_BR || account.CountryCode == domain.COUNTRY_US ||
		account.CountryCode == domain.COUNTRY_EU || account.CountryCode == domain.COUNTRY_UNKNOWN
	if !isKnownCountry {
		return &accountValidationError{message: fmt.Sprintf("external account country code %q is not supported", account.CountryCode)}
	}

	textFields := []string{account.Currency, account.InstitutionName, account.BranchCode, account.AccountNumber,
		account.RoutingCode, account.IBAN, account.BIC, account.CryptoNetwork, account.CryptoAddress, account.CryptoMemo}
	for _, field := range textFields {
		if !helpers.IsCleanText(field) {
			return &accountValidationError{message: "external account fields must not have control characters or invalid UTF-8"}
		}
	}

	hasBankFields := hasAnyValue(account.Currency, account.InstitutionName, account.BranchCode, account.AccountNumber,
		account.RoutingCode, account.IBAN, account.BIC)
	hasCryptoFields := hasAnyValue(account.CryptoNetwork, account.CryptoAddress, account.CryptoMemo)

	switch account.Kind {
	case domain.ACCOUNT_BANK:
		if hasCryptoFields {
			return &accountValidationError{message: "bank accounts do not accept crypto fields"}
		}
		if !hasAnyValue(account.Currency) {
			return &accountValidationError{message: "bank accounts require a currency"}
		}
		if !currencyPattern.MatchString(account.Currency) {
			return &accountValidationError{message: "bank account currency must be 3 upper-case letters"}
		}
		if !hasAnyValue(account.AccountNumber, account.IBAN) {
			return &accountValidationError{message: "bank accounts require an account number or an IBAN"}
		}
	case domain.ACCOUNT_CRYPTO:
		if hasBankFields {
			return &accountValidationError{message: "crypto accounts do not accept bank fields"}
		}
		isAddressInformed := hasAnyValue(account.CryptoNetwork) && hasAnyValue(account.CryptoAddress)
		if !isAddressInformed {
			return &accountValidationError{message: "crypto accounts require a network and an address"}
		}
	default:
		return &accountValidationError{message: fmt.Sprintf("external account kind %q is invalid", account.Kind)}
	}

	return nil
}

// normalizeAccount returns a copy of the account with every text field trimmed and the currency in upper-case; the
// identifiers are not copied
func normalizeAccount(account *domain.Account) *domain.Account {
	normalized := *account
	normalized.OwnerID = strings.TrimSpace(account.OwnerID)
	normalized.Currency = strings.ToUpper(strings.TrimSpace(account.Currency))
	for _, field := range []*string{&normalized.InstitutionName, &normalized.BranchCode, &normalized.AccountNumber,
		&normalized.RoutingCode, &normalized.IBAN, &normalized.BIC, &normalized.CryptoNetwork, &normalized.CryptoAddress,
		&normalized.CryptoMemo} {
		*field = strings.TrimSpace(*field)
	}
	normalized.Identifiers = nil
	return &normalized
}

func hasAnyValue(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}
