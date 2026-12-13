package services

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

// # Main Flux
func TestWalletTypeAccountRulesCases(t *testing.T) {
	tests := map[domain.WalletType]accountRequirement{
		domain.WALLET_CHECKING_CUSTODY:  accountOptional,
		domain.WALLET_CHECKING_EXTERNAL: accountRequired,
		domain.WALLET_SAVINGS:           accountForbidden,
		domain.WALLET_INVESTMENT:        accountOptional,
		domain.WALLET_CRYPTO_CUSTODY:    accountForbidden,
		domain.WALLET_CRYPTO_EXTERNAL:   accountRequired,
	}

	if len(walletTypeAccountRules) != len(tests) {
		t.Fatalf("walletTypeAccountRules has %d wallet types, want %d", len(walletTypeAccountRules), len(tests))
	}
	for walletType, want := range tests {
		got, ok := walletTypeAccountRules[walletType]
		if !ok {
			t.Fatalf("walletTypeAccountRules has no rule for %s", walletType)
		}
		if got != want {
			t.Fatalf("walletTypeAccountRules[%s] = %v, want %v", walletType, got, want)
		}
	}
}

func TestValidateWalletExternalAccountCases(t *testing.T) {
	accountID := uuid.NewString()

	tests := []struct {
		name       string
		walletType domain.WalletType
		accountID  *string
	}{
		{"checking custody without external account", domain.WALLET_CHECKING_CUSTODY, nil},
		{"checking custody with external account", domain.WALLET_CHECKING_CUSTODY, &accountID},
		{"checking external with external account", domain.WALLET_CHECKING_EXTERNAL, &accountID},
		{"savings without external account", domain.WALLET_SAVINGS, nil},
		{"investment without external account", domain.WALLET_INVESTMENT, nil},
		{"investment with external account", domain.WALLET_INVESTMENT, &accountID},
		{"crypto custody without external account", domain.WALLET_CRYPTO_CUSTODY, nil},
		{"crypto external with external account", domain.WALLET_CRYPTO_EXTERNAL, &accountID},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := newTestValidWallet(test.walletType, test.accountID)

			if err := validateWallet(wallet); err != nil {
				t.Fatalf("unexpected error for %s: %v", test.walletType, err)
			}
			assertWalletAccountUnchanged(t, wallet, test.accountID)
		})
	}
}

// # Failures
func TestValidateWalletRejectsInvalidExternalAccount(t *testing.T) {
	accountID := uuid.NewString()
	invalidAccountID := "not-a-uuid"

	tests := []struct {
		name       string
		walletType domain.WalletType
		accountID  *string
	}{
		{"checking external without external account", domain.WALLET_CHECKING_EXTERNAL, nil},
		{"crypto external without external account", domain.WALLET_CRYPTO_EXTERNAL, nil},
		{"savings with external account", domain.WALLET_SAVINGS, &accountID},
		{"crypto custody with external account", domain.WALLET_CRYPTO_CUSTODY, &accountID},
		{"external account id is not a UUID", domain.WALLET_CHECKING_EXTERNAL, &invalidAccountID},
		{"optional external account id is not a UUID", domain.WALLET_CHECKING_CUSTODY, &invalidAccountID},
		{"removed wallet type", domain.WalletType("CHECKING"), nil},
		{"empty wallet type", domain.WalletType(""), nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := newTestValidWallet(test.walletType, test.accountID)

			err := validateWallet(wallet)
			if !errors.Is(err, ErrInvalidWallet) {
				t.Fatalf("expected ErrInvalidWallet for %s with external account %v, got %v", test.walletType, test.accountID, err)
			}
			assertWalletAccountUnchanged(t, wallet, test.accountID)
		})
	}
}

func TestWalletValidationErrorMessageAndSentinel(t *testing.T) {
	err := &walletValidationError{message: "reason"}

	if got := err.Error(); got != "WalletValidationError:reason" {
		t.Fatalf("Error() = %q, want %q", got, "WalletValidationError:reason")
	}
	if !errors.Is(err, ErrInvalidWallet) || err.Unwrap() != ErrInvalidWallet {
		t.Fatalf("expected the error to wrap ErrInvalidWallet, got %v", err.Unwrap())
	}
}

// helpers
func newTestValidWallet(walletType domain.WalletType, accountID *string) *domain.Wallet {
	return &domain.Wallet{
		Type:      walletType,
		Status:    domain.WALLET_ACTIVE,
		OwnerID:   uuid.NewString(),
		AssetID:   uuid.NewString(),
		AccountID: accountID,
	}
}

func assertWalletAccountUnchanged(t *testing.T, wallet *domain.Wallet, want *string) {
	t.Helper()
	if wallet.AccountID != want {
		t.Fatalf("wallet external account changed: got %v, want %v", wallet.AccountID, want)
	}
}

// # Main Flux
func TestHasOwnerIdentityCases(t *testing.T) {
	tests := []struct {
		name  string
		owner *domain.Owner
		want  bool
	}{
		{"nil owner", nil, false},
		{"empty owner", &domain.Owner{}, false},
		{"owner with only the id", &domain.Owner{ID: "owner-id"}, false},
		{"owner with the unique identifier", &domain.Owner{UniqueIdentifier: "52998224725"}, true},
		{"owner with the type", &domain.Owner{Type: domain.OWNER_INDIVIDUAL}, true},
		{"owner with the country", &domain.Owner{CountryCode: domain.COUNTRY_BR}, true},
		{"owner with the whole identity", &domain.Owner{Type: domain.OWNER_COMPANY, CountryCode: domain.COUNTRY_US, UniqueIdentifier: "123456789"}, true},
		{"owner with the id and one identity field", &domain.Owner{ID: "owner-id", CountryCode: domain.COUNTRY_EU}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var want domain.Owner
			if test.owner != nil {
				want = *test.owner
			}

			if got := hasOwnerIdentity(test.owner); got != test.want {
				t.Fatalf("hasOwnerIdentity = %v, want %v", got, test.want)
			}
			if test.owner != nil && *test.owner != want {
				t.Fatalf("owner changed: got %+v, want %+v", *test.owner, want)
			}
		})
	}
}

func TestValidateCreateWalletInputCases(t *testing.T) {
	const canonicalAccountID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

	tests := []struct {
		name          string
		input         func() *CreateWalletInput
		wantOwnerID   string
		wantAccountID string // "" for nil
	}{
		{"existing owner", func() *CreateWalletInput { return &CreateWalletInput{OwnerID: "owner-id"} }, "owner-id", ""},
		{"existing owner with surrounding spaces", func() *CreateWalletInput { return &CreateWalletInput{OwnerID: "  owner-id\n"} }, "owner-id", ""},
		{"owner identity", func() *CreateWalletInput {
			return &CreateWalletInput{Owner: &domain.Owner{CountryCode: domain.COUNTRY_BR, Type: domain.OWNER_INDIVIDUAL, UniqueIdentifier: "529.982.247-25"}}
		}, "", ""},
		{"owner identity with only the id of the owner", func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", Owner: &domain.Owner{ID: "ignored"}}
		}, "owner-id", ""},
		{"canonical external account", func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", AccountID: ptrTo(canonicalAccountID)}
		}, "owner-id", canonicalAccountID},
		{"upper-case external account", func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", AccountID: ptrTo("AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE")}
		}, "owner-id", canonicalAccountID},
		{"external account with braces", func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", AccountID: ptrTo("{AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE}")}
		}, "owner-id", canonicalAccountID},
		{"external account with urn prefix", func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", AccountID: ptrTo("urn:uuid:aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")}
		}, "owner-id", canonicalAccountID},
		{"external account without hyphens", func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", AccountID: ptrTo("AAAAAAAABBBBCCCCDDDDEEEEEEEEEEEE")}
		}, "owner-id", canonicalAccountID},
		{"external account with surrounding spaces", func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", AccountID: ptrTo(" \t" + canonicalAccountID + "\n")}
		}, "owner-id", canonicalAccountID},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := test.input()

			if err := validateCreateWalletInput(input); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if input.OwnerID != test.wantOwnerID {
				t.Fatalf("owner id = %q, want %q", input.OwnerID, test.wantOwnerID)
			}
			assertOptionalString(t, "external account id", input.AccountID, test.wantAccountID)
		})
	}
}

func TestValidateCreateWalletInputDoesNotChangeTheStringOfTheCaller(t *testing.T) {
	accountID := "AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE"
	input := &CreateWalletInput{OwnerID: "owner-id", AccountID: &accountID}

	if err := validateCreateWalletInput(input); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if accountID != "AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE" {
		t.Fatalf("the string of the caller changed to %q", accountID)
	}
}

func TestValidateWalletAssetCases(t *testing.T) {
	asset := &domain.Asset{Code: domain.ASSET_BRL, Status: domain.ASSET_ACTIVE}
	want := *asset

	if err := validateActiveAsset(asset); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *asset != want {
		t.Fatalf("asset changed: got %+v, want %+v", *asset, want)
	}
}

func TestValidateWalletAccountCases(t *testing.T) {
	accountID := uuid.NewString()
	ownerID := uuid.NewString()

	tests := []struct {
		name       string
		walletType domain.WalletType
		withID     bool
		kind       domain.AccountKind
	}{
		{"wallet without external account", domain.WALLET_CHECKING_CUSTODY, false, domain.ACCOUNT_BANK},
		{"checking custody with a bank account", domain.WALLET_CHECKING_CUSTODY, true, domain.ACCOUNT_BANK},
		{"checking custody with a crypto account", domain.WALLET_CHECKING_CUSTODY, true, domain.ACCOUNT_CRYPTO},
		{"checking external with a bank account", domain.WALLET_CHECKING_EXTERNAL, true, domain.ACCOUNT_BANK},
		{"investment with a bank account", domain.WALLET_INVESTMENT, true, domain.ACCOUNT_BANK},
		{"investment with a crypto account", domain.WALLET_INVESTMENT, true, domain.ACCOUNT_CRYPTO},
		{"crypto external with a crypto account", domain.WALLET_CRYPTO_EXTERNAL, true, domain.ACCOUNT_CRYPTO},
		{"savings with a bank account is left to the wallet validation", domain.WALLET_SAVINGS, true, domain.ACCOUNT_BANK},
		{"crypto custody with a crypto account is left to the wallet validation", domain.WALLET_CRYPTO_CUSTODY, true, domain.ACCOUNT_CRYPTO},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := &domain.Wallet{ID: "wallet", Type: test.walletType, OwnerID: ownerID}
			var account *domain.Account
			if test.withID {
				wallet.AccountID = &accountID
				account = &domain.Account{ID: accountID, OwnerID: ownerID, Kind: test.kind}
			}
			wantWallet, wantAccount := *wallet, domain.Account{}
			if account != nil {
				wantAccount = *account
			}

			if err := validateWalletAccount(wallet, account); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if *wallet != wantWallet || (account != nil && !reflect.DeepEqual(*account, wantAccount)) {
				t.Fatalf("wallet or account changed: wallet %+v account %+v", wallet, account)
			}
		})
	}
}

func TestValidateWalletAccountIgnoresWalletWithoutAccountOrNilWallet(t *testing.T) {
	account := &domain.Account{ID: uuid.NewString(), OwnerID: uuid.NewString(), Kind: domain.ACCOUNT_BANK}

	tests := []struct {
		name    string
		wallet  *domain.Wallet
		account *domain.Account
	}{
		{"nil wallet", nil, account},
		{"nil wallet and account", nil, nil},
		{"wallet without account id and with an account", &domain.Wallet{Type: domain.WALLET_CHECKING_EXTERNAL}, account},
		{"wallet without account id and without account", &domain.Wallet{Type: domain.WALLET_CRYPTO_EXTERNAL}, nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validateWalletAccount(test.wallet, test.account); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidateWalletCases(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domain.Wallet)
	}{
		{"active wallet", nil},
		{"inactive wallet", func(w *domain.Wallet) { w.Status = domain.WALLET_INACTIVE }},
		{"wallet with balances", func(w *domain.Wallet) { w.FreeBalance, w.ReservedBalance, w.HoldBalance = 1, 2, 3 }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := newTestValidWallet(domain.WALLET_SAVINGS, nil)
			if test.change != nil {
				test.change(wallet)
			}
			want := *wallet

			if err := validateWallet(wallet); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if *wallet != want {
				t.Fatalf("wallet changed: got %+v, want %+v", *wallet, want)
			}
		})
	}
}

func TestValidateBalanceIncreaseCases(t *testing.T) {
	tests := []struct {
		name    string
		balance int64
		amount  int64
		wantErr bool
	}{
		{"empty balance", 0, 1, false},
		{"balance up to the largest value", math.MaxInt64 - 1, 1, false},
		{"largest amount into an empty balance", 0, math.MaxInt64, false},
		{"largest balance with a zero amount", math.MaxInt64, 0, false},
		{"largest balance with one more", math.MaxInt64, 1, true},
		{"sum one above the largest value", math.MaxInt64 - 10, 11, true},
		{"largest amount into a balance of one", 1, math.MaxInt64, true},
		{"two largest values", math.MaxInt64, math.MaxInt64, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateBalanceIncrease(test.balance, test.amount, "free")

			if (err != nil) != test.wantErr {
				t.Fatalf("validateBalanceIncrease(%d, %d) error = %v, wantErr %v", test.balance, test.amount, err, test.wantErr)
			}
		})
	}
}

func TestValidateBalanceCheckersCases(t *testing.T) {
	checkers := []struct {
		name  string
		check func(*domain.Wallet, int64) error
		pick  func(*domain.Wallet) *int64
	}{
		{"free balance", validateFreeBalance, func(w *domain.Wallet) *int64 { return &w.FreeBalance }},
		{"reserved balance", validateReservedBalance, func(w *domain.Wallet) *int64 { return &w.ReservedBalance }},
		{"hold balance", validateHoldBalance, func(w *domain.Wallet) *int64 { return &w.HoldBalance }},
	}
	amounts := []struct {
		name    string
		balance int64
		amount  int64
		wantErr bool
	}{
		{"amount equal to the balance", 100, 100, false},
		{"amount below the balance", 100, 1, false},
		{"largest balance and amount", math.MaxInt64, math.MaxInt64, false},
		{"amount one above the balance", 100, 101, true},
		{"empty balance", 0, 1, true},
		{"zero amount", 100, 0, true},
		{"negative amount", 100, -1, true},
		{"smallest int64 amount", 100, math.MinInt64, true},
	}

	for _, checker := range checkers {
		for _, amount := range amounts {
			t.Run(checker.name+"/"+amount.name, func(t *testing.T) {
				wallet := &domain.Wallet{FreeBalance: 7, ReservedBalance: 8, HoldBalance: 9}
				*checker.pick(wallet) = amount.balance
				want := *wallet

				err := checker.check(wallet, amount.amount)

				if (err != nil) != amount.wantErr {
					t.Fatalf("error = %v, wantErr %v", err, amount.wantErr)
				}
				if *wallet != want {
					t.Fatalf("wallet changed: got %+v, want %+v", *wallet, want)
				}
			})
		}
	}
}

func TestValidateAmountCases(t *testing.T) {
	tests := []struct {
		amount  int64
		wantErr bool
	}{
		{1, false}, {math.MaxInt64, false}, {0, true}, {-1, true}, {math.MinInt64, true},
	}

	for _, test := range tests {
		t.Run(fmt.Sprint(test.amount), func(t *testing.T) {
			if err := validateAmount(test.amount); (err != nil) != test.wantErr {
				t.Fatalf("validateAmount(%d) error = %v, wantErr %v", test.amount, err, test.wantErr)
			}
		})
	}
}

// # Failures
func TestValidateCreateWalletInputRejectsInvalidInput(t *testing.T) {
	invalidAccountIDs := []string{"", "  ", "not-a-uuid", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeee", "gggggggg-bbbb-cccc-dddd-eeeeeeeeeeee", "{aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}

	tests := []struct {
		name  string
		input func() *CreateWalletInput
	}{
		{"nil input", func() *CreateWalletInput { return nil }},
		{"no owner at all", func() *CreateWalletInput { return &CreateWalletInput{} }},
		{"blank owner id", func() *CreateWalletInput { return &CreateWalletInput{OwnerID: " \t\n"} }},
		{"owner without identity", func() *CreateWalletInput { return &CreateWalletInput{Owner: &domain.Owner{}} }},
		{"owner with only an id", func() *CreateWalletInput { return &CreateWalletInput{Owner: &domain.Owner{ID: "owner-id"}} }},
		{"owner id and owner identity", func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", Owner: &domain.Owner{CountryCode: domain.COUNTRY_BR}}
		}},
		{"owner id and a full owner identity", func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", Owner: &domain.Owner{CountryCode: domain.COUNTRY_BR, Type: domain.OWNER_INDIVIDUAL, UniqueIdentifier: "52998224725"}}
		}},
	}
	for _, accountID := range invalidAccountIDs {
		tests = append(tests, struct {
			name  string
			input func() *CreateWalletInput
		}{"invalid external account id " + fmt.Sprintf("%q", accountID), func() *CreateWalletInput {
			return &CreateWalletInput{OwnerID: "owner-id", AccountID: ptrTo(accountID)}
		}})
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := test.input()
			var wantAccountID *string
			if input != nil {
				wantAccountID = input.AccountID
			}

			err := validateCreateWalletInput(input)

			var validationErr *walletValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidWallet) {
				t.Fatalf("expected wallet validation error, got %v", err)
			}
			if input != nil && input.AccountID != wantAccountID {
				t.Fatalf("external account id changed after the failure: got %v, want %v", input.AccountID, wantAccountID)
			}
		})
	}
}

func TestValidateWalletAssetRejectsInvalidAssets(t *testing.T) {
	tests := []struct {
		name  string
		asset *domain.Asset
	}{
		{"nil asset", nil},
		{"inactive asset", &domain.Asset{Code: domain.ASSET_BRL, Status: domain.ASSET_INACTIVE}},
		{"asset without status", &domain.Asset{Code: domain.ASSET_BRL}},
		{"asset of an unknown status", &domain.Asset{Code: domain.ASSET_BRL, Status: "DELISTED"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var want domain.Asset
			if test.asset != nil {
				want = *test.asset
			}

			err := validateActiveAsset(test.asset)

			var validationErr *assetValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidAsset) {
				t.Fatalf("expected asset validation error, got %v", err)
			}
			if test.asset != nil && *test.asset != want {
				t.Fatalf("asset changed: got %+v, want %+v", *test.asset, want)
			}
		})
	}
}

func TestValidateWalletAccountRejectsInvalidAccounts(t *testing.T) {
	accountID := uuid.NewString()
	ownerID := uuid.NewString()

	tests := []struct {
		name       string
		walletType domain.WalletType
		account    func() *domain.Account
	}{
		{"account not loaded", domain.WALLET_CHECKING_CUSTODY, func() *domain.Account { return nil }},
		{"another account", domain.WALLET_CHECKING_CUSTODY, func() *domain.Account {
			return &domain.Account{ID: uuid.NewString(), OwnerID: ownerID, Kind: domain.ACCOUNT_BANK}
		}},
		{"account without id", domain.WALLET_CHECKING_CUSTODY, func() *domain.Account {
			return &domain.Account{OwnerID: ownerID, Kind: domain.ACCOUNT_BANK}
		}},
		{"account of another owner", domain.WALLET_CHECKING_CUSTODY, func() *domain.Account {
			return &domain.Account{ID: accountID, OwnerID: uuid.NewString(), Kind: domain.ACCOUNT_BANK}
		}},
		{"account without owner", domain.WALLET_INVESTMENT, func() *domain.Account {
			return &domain.Account{ID: accountID, Kind: domain.ACCOUNT_BANK}
		}},
		{"checking external with a crypto account", domain.WALLET_CHECKING_EXTERNAL, func() *domain.Account {
			return &domain.Account{ID: accountID, OwnerID: ownerID, Kind: domain.ACCOUNT_CRYPTO}
		}},
		{"checking external with an account without kind", domain.WALLET_CHECKING_EXTERNAL, func() *domain.Account {
			return &domain.Account{ID: accountID, OwnerID: ownerID}
		}},
		{"crypto external with a bank account", domain.WALLET_CRYPTO_EXTERNAL, func() *domain.Account {
			return &domain.Account{ID: accountID, OwnerID: ownerID, Kind: domain.ACCOUNT_BANK}
		}},
		{"crypto external with an account of another owner", domain.WALLET_CRYPTO_EXTERNAL, func() *domain.Account {
			return &domain.Account{ID: accountID, OwnerID: uuid.NewString(), Kind: domain.ACCOUNT_CRYPTO}
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := &domain.Wallet{ID: "wallet", Type: test.walletType, OwnerID: ownerID, AccountID: &accountID}
			account := test.account()
			wantWallet := *wallet
			var wantAccount domain.Account
			if account != nil {
				wantAccount = *account
			}

			err := validateWalletAccount(wallet, account)

			var validationErr *walletValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidWallet) {
				t.Fatalf("expected wallet validation error, got %v", err)
			}
			if *wallet != wantWallet || (account != nil && !reflect.DeepEqual(*account, wantAccount)) {
				t.Fatalf("wallet or account changed: wallet %+v account %+v", wallet, account)
			}
		})
	}
}

func TestValidateWalletRejectsInvalidWallets(t *testing.T) {
	tests := []struct {
		name   string
		wallet func() *domain.Wallet
	}{
		{"nil wallet", func() *domain.Wallet { return nil }},
		{"empty owner id", func() *domain.Wallet { w := newTestValidWallet(domain.WALLET_SAVINGS, nil); w.OwnerID = ""; return w }},
		{"invalid owner id", func() *domain.Wallet {
			w := newTestValidWallet(domain.WALLET_SAVINGS, nil)
			w.OwnerID = "owner"
			return w
		}},
		{"empty asset id", func() *domain.Wallet { w := newTestValidWallet(domain.WALLET_SAVINGS, nil); w.AssetID = ""; return w }},
		{"invalid asset id", func() *domain.Wallet {
			w := newTestValidWallet(domain.WALLET_SAVINGS, nil)
			w.AssetID = "BRL"
			return w
		}},
		{"empty status", func() *domain.Wallet { w := newTestValidWallet(domain.WALLET_SAVINGS, nil); w.Status = ""; return w }},
		{"unknown status", func() *domain.Wallet {
			w := newTestValidWallet(domain.WALLET_SAVINGS, nil)
			w.Status = "CLOSED"
			return w
		}},
		{"lowercase status", func() *domain.Wallet {
			w := newTestValidWallet(domain.WALLET_SAVINGS, nil)
			w.Status = "active"
			return w
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := test.wallet()
			var want domain.Wallet
			if wallet != nil {
				want = *wallet
			}

			err := validateWallet(wallet)

			var validationErr *walletValidationError
			if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidWallet) {
				t.Fatalf("expected wallet validation error, got %v", err)
			}
			if wallet != nil && *wallet != want {
				t.Fatalf("wallet changed: got %+v, want %+v", *wallet, want)
			}
		})
	}
}
