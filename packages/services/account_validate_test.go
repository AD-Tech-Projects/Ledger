package services

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

// # Main Flux
func TestValidateAccountCases(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domain.Account)
		kind   domain.AccountKind
	}{
		{"bank account with account number", nil, domain.ACCOUNT_BANK},
		{"bank account with IBAN only", func(a *domain.Account) { a.AccountNumber, a.IBAN = "", "DE89370400440532013000" }, domain.ACCOUNT_BANK},
		{"bank account of an unknown country", func(a *domain.Account) { a.CountryCode = domain.COUNTRY_UNKNOWN }, domain.ACCOUNT_BANK},
		{"crypto account", nil, domain.ACCOUNT_CRYPTO},
		{"crypto account with memo", func(a *domain.Account) { a.CryptoMemo = "123456" }, domain.ACCOUNT_CRYPTO},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			account := newTestAccount(test.kind)
			if test.change != nil {
				test.change(account)
			}
			want := *account

			if err := validateAccount(account); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertAccountUnchanged(t, account, &want)
		})
	}
}

func TestValidateAccountMoreCases(t *testing.T) {
	tests := []struct {
		name   string
		kind   domain.AccountKind
		change func(*domain.Account)
	}{
		{"american bank account", domain.ACCOUNT_BANK, func(a *domain.Account) {
			a.CountryCode, a.Currency, a.RoutingCode = domain.COUNTRY_US, "USD", "021000021"
		}},
		{"european bank account with BIC", domain.ACCOUNT_BANK, func(a *domain.Account) {
			a.CountryCode, a.Currency, a.AccountNumber, a.IBAN, a.BIC = domain.COUNTRY_EU, "EUR", "", "DE89370400440532013000", "COBADEFFXXX"
		}},
		{"bank account with non latin text", domain.ACCOUNT_BANK, func(a *domain.Account) { a.InstitutionName = "Banco São Paulo 銀行" }},
		{"bank account with blank crypto fields", domain.ACCOUNT_BANK, func(a *domain.Account) { a.CryptoNetwork, a.CryptoAddress = " ", "   " }},
		{"crypto account with blank bank fields", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.Currency, a.IBAN = " ", "  " }},
		{"crypto account of a known country", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.CountryCode = domain.COUNTRY_US }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			account := newTestAccount(test.kind)
			test.change(account)
			want := *account

			if err := validateAccount(account); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertAccountUnchanged(t, account, &want)
		})
	}
}

func TestNormalizeAccountCases(t *testing.T) {
	tests := []struct {
		name   string
		kind   domain.AccountKind
		change func(*domain.Account)
		want   func(*domain.Account)
	}{
		{"already normalized bank account", domain.ACCOUNT_BANK, nil, nil},
		{"already normalized crypto account", domain.ACCOUNT_CRYPTO, nil, nil},
		{"lowercase currency", domain.ACCOUNT_BANK, func(a *domain.Account) { a.Currency = "brl" }, nil},
		{"currency with surrounding spaces", domain.ACCOUNT_BANK, func(a *domain.Account) { a.Currency = " \tUsd\n" },
			func(a *domain.Account) { a.Currency = "USD" }},
		{"bank fields with surrounding spaces", domain.ACCOUNT_BANK, func(a *domain.Account) {
			a.InstitutionName, a.BranchCode, a.AccountNumber = "  Bank ", "\t0001", "123456-7\n"
			a.RoutingCode, a.IBAN, a.BIC = " 021000021 ", " DE89370400440532013000", "COBADEFFXXX "
		}, func(a *domain.Account) {
			a.InstitutionName, a.BranchCode, a.AccountNumber = "Bank", "0001", "123456-7"
			a.RoutingCode, a.IBAN, a.BIC = "021000021", "DE89370400440532013000", "COBADEFFXXX"
		}},
		{"crypto fields with surrounding spaces", domain.ACCOUNT_CRYPTO, func(a *domain.Account) {
			a.CryptoNetwork, a.CryptoAddress, a.CryptoMemo = " BITCOIN ", "\nbc1qxyz\t", " 123 "
		}, func(a *domain.Account) { a.CryptoNetwork, a.CryptoAddress, a.CryptoMemo = "BITCOIN", "bc1qxyz", "123" }},
		{"owner id with surrounding spaces", domain.ACCOUNT_BANK, func(a *domain.Account) { a.OwnerID = "  " + a.OwnerID + " " },
			func(a *domain.Account) {}},
		{"blank fields become empty", domain.ACCOUNT_BANK, func(a *domain.Account) { a.BIC, a.RoutingCode, a.CryptoMemo = "   ", "\t", "\n" },
			func(a *domain.Account) { a.BIC, a.RoutingCode, a.CryptoMemo = "", "", "" }},
		{"inner spaces are kept", domain.ACCOUNT_BANK, func(a *domain.Account) { a.InstitutionName = " Big  Bank " },
			func(a *domain.Account) { a.InstitutionName = "Big  Bank" }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			base := newTestAccount(test.kind)
			account := *base
			account.Identifiers = []domain.AccountIdentifier{{ID: "identifier"}}
			if test.change != nil {
				test.change(&account)
			}
			want := base
			if test.want != nil {
				test.want(want)
			}
			original := account
			originalIdentifiers := slices.Clone(account.Identifiers)

			normalized := normalizeAccount(&account)

			if normalized == &account {
				t.Fatal("normalizeAccount must return a copy")
			}
			if !reflect.DeepEqual(*normalized, *want) {
				t.Fatalf("normalized account = %+v, want %+v", *normalized, *want)
			}
			if !reflect.DeepEqual(account.Identifiers, originalIdentifiers) || !reflect.DeepEqual(account, original) {
				t.Fatalf("the received account changed: got %+v, want %+v", account, original)
			}
		})
	}
}

func TestNormalizeAccountMakesAccountValid(t *testing.T) {
	account := newTestAccount(domain.ACCOUNT_BANK)
	account.Currency = " brl "
	account.InstitutionName = "Bank\n"
	account.AccountNumber = "\t123456-7 "

	if err := validateAccount(account); !errors.Is(err, ErrInvalidAccount) {
		t.Fatalf("an account that was not normalized must be rejected, got %v", err)
	}
	if err := validateAccount(normalizeAccount(account)); err != nil {
		t.Fatalf("unexpected error after normalizing: %v", err)
	}
}

func TestHasAnyValueCases(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   bool
	}{
		{"no values", nil, false},
		{"one empty value", []string{""}, false},
		{"only blank values", []string{"", " ", "\t\n"}, false},
		{"one value", []string{"a"}, true},
		{"value after blanks", []string{"", "  ", "x"}, true},
		{"value with surrounding spaces", []string{"  x  "}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := hasAnyValue(test.values...); got != test.want {
				t.Fatalf("hasAnyValue(%q) = %v, want %v", test.values, got, test.want)
			}
		})
	}
}

// # Failures
func TestValidateAccountRejectsInvalidAccounts(t *testing.T) {
	tests := []struct {
		name   string
		kind   domain.AccountKind
		change func(*domain.Account)
	}{
		{"empty owner id", domain.ACCOUNT_BANK, func(a *domain.Account) { a.OwnerID = "" }},
		{"invalid owner id", domain.ACCOUNT_BANK, func(a *domain.Account) { a.OwnerID = "not-a-uuid" }},
		{"unsupported country", domain.ACCOUNT_BANK, func(a *domain.Account) { a.CountryCode = "XX" }},
		{"empty kind", "", nil},
		{"invalid kind", "PAYPAL", nil},
		{"bank account without currency", domain.ACCOUNT_BANK, func(a *domain.Account) { a.Currency = " " }},
		{"bank account without account number and IBAN", domain.ACCOUNT_BANK, func(a *domain.Account) { a.AccountNumber, a.IBAN = "", "" }},
		{"bank account with crypto address", domain.ACCOUNT_BANK, func(a *domain.Account) { a.CryptoAddress = "bc1qxyz" }},
		{"bank account with crypto memo", domain.ACCOUNT_BANK, func(a *domain.Account) { a.CryptoMemo = "123" }},
		{"crypto account without network", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.CryptoNetwork = "" }},
		{"crypto account without address", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.CryptoAddress = "" }},
		{"crypto account with currency", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.Currency = "BRL" }},
		{"crypto account with IBAN", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.IBAN = "DE89370400440532013000" }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			account := newTestAccount(test.kind)
			if test.change != nil {
				test.change(account)
			}
			want := *account

			err := validateAccount(account)
			var validationErr *accountValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidAccount) {
				t.Fatalf("expected external account validation error, got %v", err)
			}
			assertAccountUnchanged(t, account, &want)
		})
	}
}

func TestValidateAccountRejectsMoreInvalidAccounts(t *testing.T) {
	uncleanTexts := []struct {
		name string
		text string
	}{{"NUL character", "a\x00b"}, {"line break", "a\nb"}, {"tab", "a\tb"}, {"escape character", "a\x1bb"}, {"invalid UTF-8", "a\xffb"}}
	fields := []struct {
		name string
		kind domain.AccountKind
		set  func(*domain.Account, string)
	}{
		{"institution name", domain.ACCOUNT_BANK, func(a *domain.Account, v string) { a.InstitutionName = v }},
		{"branch code", domain.ACCOUNT_BANK, func(a *domain.Account, v string) { a.BranchCode = v }},
		{"account number", domain.ACCOUNT_BANK, func(a *domain.Account, v string) { a.AccountNumber = v }},
		{"routing code", domain.ACCOUNT_BANK, func(a *domain.Account, v string) { a.RoutingCode = v }},
		{"IBAN", domain.ACCOUNT_BANK, func(a *domain.Account, v string) { a.IBAN = v }},
		{"BIC", domain.ACCOUNT_BANK, func(a *domain.Account, v string) { a.BIC = v }},
		{"crypto network", domain.ACCOUNT_CRYPTO, func(a *domain.Account, v string) { a.CryptoNetwork = v }},
		{"crypto address", domain.ACCOUNT_CRYPTO, func(a *domain.Account, v string) { a.CryptoAddress = v }},
		{"crypto memo", domain.ACCOUNT_CRYPTO, func(a *domain.Account, v string) { a.CryptoMemo = v }},
	}

	for _, field := range fields {
		for _, text := range uncleanTexts {
			t.Run(field.name+"/"+text.name, func(t *testing.T) {
				account := newTestAccount(field.kind)
				field.set(account, text.text)
				want := *account

				err := validateAccount(account)

				var validationErr *accountValidationError
				if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidAccount) {
					t.Fatalf("expected external account validation error, got %v", err)
				}
				assertAccountUnchanged(t, account, &want)
			})
		}
	}

	tests := []struct {
		name   string
		kind   domain.AccountKind
		change func(*domain.Account)
	}{
		{"lowercase currency", domain.ACCOUNT_BANK, func(a *domain.Account) { a.Currency = "brl" }},
		{"currency with two letters", domain.ACCOUNT_BANK, func(a *domain.Account) { a.Currency = "BR" }},
		{"currency with four letters", domain.ACCOUNT_BANK, func(a *domain.Account) { a.Currency = "BRLL" }},
		{"currency with a digit", domain.ACCOUNT_BANK, func(a *domain.Account) { a.Currency = "B1L" }},
		{"currency with surrounding spaces", domain.ACCOUNT_BANK, func(a *domain.Account) { a.Currency = " BRL " }},
		{"currency with a non ASCII letter", domain.ACCOUNT_BANK, func(a *domain.Account) { a.Currency = "BRÇ" }},
		{"bank account with blank account number and IBAN", domain.ACCOUNT_BANK, func(a *domain.Account) { a.AccountNumber, a.IBAN = " ", "\t" }},
		{"bank account with a crypto network only", domain.ACCOUNT_BANK, func(a *domain.Account) { a.CryptoNetwork = "BITCOIN" }},
		{"crypto account with the bank institution", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.InstitutionName = "Bank" }},
		{"crypto account with the account number", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.AccountNumber = "123" }},
		{"crypto account with the routing code", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.RoutingCode = "021000021" }},
		{"crypto account with the BIC", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.BIC = "COBADEFFXXX" }},
		{"crypto account with the branch code", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.BranchCode = "0001" }},
		{"crypto account with a blank network", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.CryptoNetwork = "  " }},
		{"crypto account with a blank address", domain.ACCOUNT_CRYPTO, func(a *domain.Account) { a.CryptoAddress = "\t" }},
		{"lowercase kind", "bank", nil},
		{"empty owner id with spaces", domain.ACCOUNT_BANK, func(a *domain.Account) { a.OwnerID = " " }},
		{"lowercase country", domain.ACCOUNT_BANK, func(a *domain.Account) { a.CountryCode = "br" }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			account := newTestAccount(test.kind)
			if test.change != nil {
				test.change(account)
			}
			want := *account

			err := validateAccount(account)

			var validationErr *accountValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidAccount) {
				t.Fatalf("expected external account validation error, got %v", err)
			}
			assertAccountUnchanged(t, account, &want)
		})
	}
}

func TestValidateAccountRejectsNilAccount(t *testing.T) {
	if err := validateAccount(nil); !errors.Is(err, ErrInvalidAccount) {
		t.Fatalf("expected invalid external account error, got %v", err)
	}
}

func TestAccountValidationErrorMessageAndSentinel(t *testing.T) {
	err := &accountValidationError{message: "reason"}

	if got := err.Error(); got != "AccountValidationError:reason" {
		t.Fatalf("Error() = %q, want %q", got, "AccountValidationError:reason")
	}
	if !errors.Is(err, ErrInvalidAccount) || err.Unwrap() != ErrInvalidAccount {
		t.Fatalf("expected the error to wrap ErrInvalidAccount, got %v", err.Unwrap())
	}
}

// helpers
func newTestAccount(kind domain.AccountKind) *domain.Account {
	account := &domain.Account{
		ID:          uuid.NewString(),
		OwnerID:     uuid.NewString(),
		Kind:        kind,
		CountryCode: domain.COUNTRY_BR,
	}
	switch kind {
	case domain.ACCOUNT_BANK:
		account.Currency = "BRL"
		account.InstitutionName = "Bank"
		account.BranchCode = "0001"
		account.AccountNumber = "123456-7"
	case domain.ACCOUNT_CRYPTO:
		account.CountryCode = domain.COUNTRY_UNKNOWN
		account.CryptoNetwork = "BITCOIN"
		account.CryptoAddress = "bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq"
	}
	return account
}

func assertAccountUnchanged(t *testing.T, account *domain.Account, want *domain.Account) {
	t.Helper()
	if account.Kind != want.Kind || account.Currency != want.Currency || account.AccountNumber != want.AccountNumber ||
		account.IBAN != want.IBAN || account.CryptoNetwork != want.CryptoNetwork || account.CryptoAddress != want.CryptoAddress {
		t.Fatalf("external account changed: got %+v, want %+v", account, want)
	}
}
