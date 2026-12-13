package services

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

var (
	testBackedAssetTypes   = []domain.AssetType{domain.ASSET_FIAT, domain.ASSET_CRYPTO}
	testUnbackedAssetTypes = []domain.AssetType{domain.ASSET_UNBACKED}
	testAllAssetTypes      = []domain.AssetType{domain.ASSET_FIAT, domain.ASSET_CRYPTO, domain.ASSET_UNBACKED}
)

type testLedgerAccountSpec struct {
	code      string
	name      string
	accType   domain.LedgerAccountType
	direction domain.LedgerBalanceDirection
}

// # Main Flux
func TestBuildAssetLedgerAccountsCases(t *testing.T) {
	backedSpecs := []testLedgerAccountSpec{
		{"1001-%s", "Reservas da plataforma (%s)", domain.LEDGER_ACCOUNT_ASSET, domain.LEDGER_ACCOUNT_DEBIT},
		{"2001-%s", "Saldo disponível dos usuários (%s)", domain.LEDGER_ACCOUNT_LIABILITY, domain.LEDGER_ACCOUNT_CREDIT},
		{"2002-%s", "Saldo reservado dos usuários (%s)", domain.LEDGER_ACCOUNT_LIABILITY, domain.LEDGER_ACCOUNT_CREDIT},
		{"2003-%s", "Saldo retido dos usuários (%s)", domain.LEDGER_ACCOUNT_LIABILITY, domain.LEDGER_ACCOUNT_CREDIT},
		{"3101-%s", "Conversão de ativos (%s)", domain.LEDGER_ACCOUNT_EQUITY, domain.LEDGER_ACCOUNT_CREDIT},
		{"4001-%s", "Receita com tarifas (%s)", domain.LEDGER_ACCOUNT_REVENUE, domain.LEDGER_ACCOUNT_CREDIT},
		{"5001-%s", "Despesas com rendimentos (%s)", domain.LEDGER_ACCOUNT_EXPENSE, domain.LEDGER_ACCOUNT_DEBIT},
	}
	unbackedSpecs := []testLedgerAccountSpec{
		{"2001-%s", "Saldo disponível dos usuários (%s)", domain.LEDGER_ACCOUNT_LIABILITY, domain.LEDGER_ACCOUNT_CREDIT},
		{"2002-%s", "Saldo reservado dos usuários (%s)", domain.LEDGER_ACCOUNT_LIABILITY, domain.LEDGER_ACCOUNT_CREDIT},
		{"2003-%s", "Saldo retido dos usuários (%s)", domain.LEDGER_ACCOUNT_LIABILITY, domain.LEDGER_ACCOUNT_CREDIT},
		{"3101-%s", "Conversão de ativos (%s)", domain.LEDGER_ACCOUNT_EQUITY, domain.LEDGER_ACCOUNT_CREDIT},
		{"5002-%s", "Despesas com programa de pontos (%s)", domain.LEDGER_ACCOUNT_EXPENSE, domain.LEDGER_ACCOUNT_DEBIT},
	}

	tests := []struct {
		name      string
		assetType domain.AssetType
		code      domain.AssetCode
		specs     []testLedgerAccountSpec
	}{
		{"fiat asset", domain.ASSET_FIAT, domain.ASSET_BRL, backedSpecs},
		{"crypto asset", domain.ASSET_CRYPTO, domain.ASSET_BTC, backedSpecs},
		{"crypto asset with a long code", domain.ASSET_CRYPTO, domain.ASSET_USDT, backedSpecs},
		{"unbacked asset", domain.ASSET_UNBACKED, domain.ASSET_POINTS, unbackedSpecs},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := newTestLedgerAsset(test.assetType, test.code)
			want := *asset

			accounts, err := buildAssetLedgerAccounts(asset)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(accounts) != len(test.specs) {
				t.Fatalf("ledger accounts = %d, want %d", len(accounts), len(test.specs))
			}
			ids := make(map[string]bool)
			for index, spec := range test.specs {
				account := accounts[index]
				wantCode := strings.Replace(spec.code, "%s", string(test.code), 1)
				wantName := strings.Replace(spec.name, "%s", string(test.code), 1)
				if account.Code != wantCode || account.Name != wantName || account.Type != spec.accType ||
					account.NormalBalanceDirection != spec.direction {
					t.Fatalf("ledger account %d = %s %q %s %s, want %s %q %s %s", index, account.Code, account.Name, account.Type,
						account.NormalBalanceDirection, wantCode, wantName, spec.accType, spec.direction)
				}
				if account.Status != domain.LEDGER_ACCOUNT_ACTIVE || account.AssetID != asset.ID {
					t.Fatalf("ledger account %s status/asset = %s/%s, want ACTIVE/%s", account.Code, account.Status, account.AssetID, asset.ID)
				}
				if _, err := uuid.Parse(account.ID); err != nil || ids[account.ID] {
					t.Fatalf("ledger account %s has an invalid or repeated ID %q", account.Code, account.ID)
				}
				ids[account.ID] = true
				if err := validateLedgerAccount(account); err != nil {
					t.Fatalf("ledger account %s is not valid: %v", account.Code, err)
				}
			}
			if *asset != want {
				t.Fatalf("asset changed: got %+v, want %+v", asset, want)
			}
		})
	}
}

// NOTE - the seed registers the chart of accounts in the database, so the accounts that the code builds must be the same
func TestBuildAssetLedgerAccountsMatchesChartOfAccountsSeed(t *testing.T) {
	paths, err := filepath.Glob("../../seeds/*chart-of-accounts-seed.sql")
	if err != nil || len(paths) != 1 {
		t.Fatalf("expected one chart of accounts seed file, got %v (error %v)", paths, err)
	}
	content, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	rowPattern := regexp.MustCompile(`\('(\d{4})',\s*'([^']+)',\s*'([A-Z]+)',\s*'([A-Z]+)',\s*'([A-Z,]+)'\)`)
	rows := rowPattern.FindAllStringSubmatch(string(content), -1)
	if len(rows) != len(ledgerBaseAccounts) {
		t.Fatalf("seed has %d base accounts, want %d", len(rows), len(ledgerBaseAccounts))
	}

	assets := []struct {
		assetType domain.AssetType
		code      domain.AssetCode
	}{
		{domain.ASSET_FIAT, domain.ASSET_BRL},
		{domain.ASSET_FIAT, domain.ASSET_USD},
		{domain.ASSET_FIAT, domain.ASSET_EUR},
		{domain.ASSET_CRYPTO, domain.ASSET_BTC},
		{domain.ASSET_CRYPTO, domain.ASSET_ETH},
		{domain.ASSET_CRYPTO, domain.ASSET_USDT},
		{domain.ASSET_UNBACKED, domain.ASSET_POINTS},
	}

	for _, item := range assets {
		t.Run(string(item.code), func(t *testing.T) {
			// code -> "name|type|direction" registered by the seed for the asset
			wantAccounts := make(map[string]string)
			for _, row := range rows {
				if slices.Contains(strings.Split(row[5], ","), string(item.code)) {
					wantAccounts[row[1]+"-"+string(item.code)] = row[2] + " (" + string(item.code) + ")|" + row[3] + "|" + row[4]
				}
			}

			accounts, err := buildAssetLedgerAccounts(newTestLedgerAsset(item.assetType, item.code))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			gotAccounts := make(map[string]string)
			for _, account := range accounts {
				gotAccounts[account.Code] = account.Name + "|" + string(account.Type) + "|" + string(account.NormalBalanceDirection)
			}
			if len(gotAccounts) != len(wantAccounts) {
				t.Fatalf("accounts = %v, seed = %v", gotAccounts, wantAccounts)
			}
			for code, want := range wantAccounts {
				if gotAccounts[code] != want {
					t.Fatalf("account %s = %q, seed has %q", code, gotAccounts[code], want)
				}
			}
		})
	}
}

func TestIsBackedAssetCases(t *testing.T) {
	tests := []struct {
		name      string
		assetType domain.AssetType
		want      bool
	}{
		{"fiat", domain.ASSET_FIAT, true},
		{"crypto", domain.ASSET_CRYPTO, true},
		{"unbacked", domain.ASSET_UNBACKED, false},
		{"empty type", "", false},
		{"lowercase type", "fiat", false},
		{"unknown type", "COMMODITY", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isBackedAsset(test.assetType); got != test.want {
				t.Fatalf("isBackedAsset(%q) = %v, want %v", test.assetType, got, test.want)
			}
		})
	}
}

func TestLedgerAccountCodeCases(t *testing.T) {
	tests := []struct {
		name      string
		base      string
		assetCode domain.AssetCode
		want      string
	}{
		{"platform reserves of BRL", ledgerPlatformReserves, domain.ASSET_BRL, "1001-BRL"},
		{"available balance of points", ledgerAvailableBalance, domain.ASSET_POINTS, "2001-POINTS"},
		{"empty asset code", ledgerFeeRevenue, "", "4001-"},
		{"empty base", "", domain.ASSET_BTC, "-BTC"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ledgerAccountCode(test.base, test.assetCode); got != test.want {
				t.Fatalf("ledgerAccountCode(%q, %q) = %q, want %q", test.base, test.assetCode, got, test.want)
			}
		})
	}
}

func TestBuildPostingLinesCases(t *testing.T) {
	transferLines := []string{"2001@src>2003@src", "2003@src>2003@dst", "2003@dst>2001@dst"}

	tests := []struct {
		name            string
		transactionType domain.TransactionType
		assetTypes      []domain.AssetType
		withSource      bool
		withDestination bool
		want            []string
	}{
		{"deposit of a backed asset", domain.TRANSACTION_DEPOSIT, testBackedAssetTypes, false, true, []string{"1001>2001@dst"}},
		{"deposit of an unbacked asset", domain.TRANSACTION_DEPOSIT, testUnbackedAssetTypes, false, true, []string{"5002>2001@dst"}},
		{"yield of a backed asset", domain.TRANSACTION_YIELD, testBackedAssetTypes, false, true, []string{"5001>2001@dst"}},
		{"yield of an unbacked asset", domain.TRANSACTION_YIELD, testUnbackedAssetTypes, false, true, []string{"5002>2001@dst"}},
		{"yield generated by another backed wallet does not touch it", domain.TRANSACTION_YIELD, testBackedAssetTypes, true, true, []string{"5001>2001@dst"}},
		{"yield generated by another unbacked wallet does not touch it", domain.TRANSACTION_YIELD, testUnbackedAssetTypes, true, true, []string{"5002>2001@dst"}},
		{"withdrawal of a backed asset", domain.TRANSACTION_WITHDRAWAL, testBackedAssetTypes, true, false, []string{"2001@src>1001"}},
		{"transfer", domain.TRANSACTION_TRANSFER, testAllAssetTypes, true, true, transferLines},
		{"fee without revenue wallet", domain.TRANSACTION_FEE, testBackedAssetTypes, true, false, []string{"2001@src>4001"}},
		{"fee paid to a revenue wallet", domain.TRANSACTION_FEE, testAllAssetTypes, true, true, transferLines},
		{"purchase without seller wallet", domain.TRANSACTION_PURCHASE, testAllAssetTypes, true, false, []string{"2001@src>3101"}},
		{"purchase paid to a seller wallet", domain.TRANSACTION_PURCHASE, testAllAssetTypes, true, true, transferLines},
		{"sale without buyer wallet", domain.TRANSACTION_SALE, testAllAssetTypes, false, true, []string{"3101>2001@dst"}},
		{"sale with buyer wallet", domain.TRANSACTION_SALE, testAllAssetTypes, true, true, transferLines},
		{"reserve", domain.TRANSACTION_RESERVE, testAllAssetTypes, true, false, []string{"2001@src>2002@src"}},
		{"release", domain.TRANSACTION_RELEASE, testAllAssetTypes, true, false, []string{"2002@src>2001@src"}},
		{"hold", domain.TRANSACTION_HOLD, testAllAssetTypes, true, false, []string{"2001@src>2003@src"}},
		{"unhold", domain.TRANSACTION_UNHOLD, testAllAssetTypes, true, false, []string{"2003@src>2001@src"}},
	}

	for _, test := range tests {
		for _, assetType := range test.assetTypes {
			t.Run(test.name+"/"+string(assetType), func(t *testing.T) {
				source, destination := newTestPostingWallets(test.withSource, test.withDestination)
				wantSource, wantDestination := *source, *destination

				lines, err := buildPostingLines(test.transactionType, assetType, walletIf(source, test.withSource), walletIf(destination, test.withDestination))
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}

				got := describePostingLines(lines, walletIf(source, test.withSource), walletIf(destination, test.withDestination))
				if !slices.Equal(got, test.want) {
					t.Fatalf("posting lines = %v, want %v", got, test.want)
				}
				assertWalletValue(t, "source", source, test.withSource, wantSource)
				assertWalletValue(t, "destination", destination, test.withDestination, wantDestination)
			})
		}
	}
}

// # Failures
func TestBuildPostingLinesRejectsInvalidPostings(t *testing.T) {
	tests := []struct {
		name            string
		transactionType domain.TransactionType
		assetTypes      []domain.AssetType
		withSource      bool
		withDestination bool
	}{
		{"deposit without destination wallet", domain.TRANSACTION_DEPOSIT, testAllAssetTypes, true, false},
		{"deposit without wallets", domain.TRANSACTION_DEPOSIT, testAllAssetTypes, false, false},
		{"yield without destination wallet", domain.TRANSACTION_YIELD, testAllAssetTypes, true, false},
		{"yield without wallets", domain.TRANSACTION_YIELD, testAllAssetTypes, false, false},
		{"withdrawal without source wallet", domain.TRANSACTION_WITHDRAWAL, testBackedAssetTypes, false, true},
		{"withdrawal without wallets", domain.TRANSACTION_WITHDRAWAL, testBackedAssetTypes, false, false},
		{"withdrawal of an unbacked asset has no counterpart account", domain.TRANSACTION_WITHDRAWAL, testUnbackedAssetTypes, true, false},
		{"transfer without source wallet", domain.TRANSACTION_TRANSFER, testAllAssetTypes, false, true},
		{"transfer without destination wallet", domain.TRANSACTION_TRANSFER, testAllAssetTypes, true, false},
		{"transfer without wallets", domain.TRANSACTION_TRANSFER, testAllAssetTypes, false, false},
		{"fee without source wallet", domain.TRANSACTION_FEE, testAllAssetTypes, false, true},
		{"fee without wallets", domain.TRANSACTION_FEE, testBackedAssetTypes, false, false},
		{"fee of an unbacked asset without revenue wallet has no counterpart account", domain.TRANSACTION_FEE, testUnbackedAssetTypes, true, false},
		{"purchase without source wallet", domain.TRANSACTION_PURCHASE, testAllAssetTypes, false, true},
		{"purchase without wallets", domain.TRANSACTION_PURCHASE, testAllAssetTypes, false, false},
		{"sale with buyer but without destination wallet", domain.TRANSACTION_SALE, testAllAssetTypes, true, false},
		{"sale without wallets", domain.TRANSACTION_SALE, testAllAssetTypes, false, false},
		{"reserve without source wallet", domain.TRANSACTION_RESERVE, testAllAssetTypes, false, true},
		{"release without source wallet", domain.TRANSACTION_RELEASE, testAllAssetTypes, false, false},
		{"hold without source wallet", domain.TRANSACTION_HOLD, testAllAssetTypes, false, true},
		{"unhold without source wallet", domain.TRANSACTION_UNHOLD, testAllAssetTypes, false, false},
		{"reversal is not posted by lines", domain.TRANSACTION_REVERSAL, testAllAssetTypes, true, true},
		{"unknown transaction type", "UNKNOWN", testAllAssetTypes, true, true},
		{"empty transaction type", "", testAllAssetTypes, true, true},
		{"lowercase transaction type", "deposit", testAllAssetTypes, true, true},
	}

	for _, test := range tests {
		for _, assetType := range test.assetTypes {
			t.Run(test.name+"/"+string(assetType), func(t *testing.T) {
				source, destination := newTestPostingWallets(test.withSource, test.withDestination)
				wantSource, wantDestination := *source, *destination

				lines, err := buildPostingLines(test.transactionType, assetType, walletIf(source, test.withSource), walletIf(destination, test.withDestination))

				var validationErr *transactionValidationError
				if !errors.As(err, &validationErr) || !errors.Is(err, ErrInvalidTransaction) {
					t.Fatalf("expected transaction validation error, got %v", err)
				}
				if len(lines) != 0 {
					t.Fatalf("posting lines = %v, want none", lines)
				}
				assertWalletValue(t, "source", source, test.withSource, wantSource)
				assertWalletValue(t, "destination", destination, test.withDestination, wantDestination)
			})
		}
	}
}

// # Main Flux
func TestPostingLedgerAccountCodesCases(t *testing.T) {
	source := &domain.Wallet{ID: "source"}
	destination := &domain.Wallet{ID: "destination"}

	tests := []struct {
		name      string
		assetCode domain.AssetCode
		lines     []ledgerPostingLine
		want      []string
	}{
		{"nil lines", domain.ASSET_BRL, nil, []string{}},
		{"no lines", domain.ASSET_BRL, []ledgerPostingLine{}, []string{}},
		{"deposit of a backed asset", domain.ASSET_BRL, []ledgerPostingLine{
			{debit: platformSide(ledgerPlatformReserves), credit: walletSide(ledgerAvailableBalance, destination)}},
			[]string{"1001-BRL", "2001-BRL"}},
		{"deposit of an unbacked asset", domain.ASSET_POINTS, []ledgerPostingLine{
			{debit: platformSide(ledgerPointsExpense), credit: walletSide(ledgerAvailableBalance, destination)}},
			[]string{"2001-POINTS", "5002-POINTS"}},
		{"codes are sorted, not in the order of the lines", domain.ASSET_BTC, []ledgerPostingLine{
			{debit: platformSide(ledgerYieldExpense), credit: walletSide(ledgerHeldBalance, destination)},
			{debit: walletSide(ledgerAvailableBalance, source), credit: platformSide(ledgerFeeRevenue)}},
			[]string{"2001-BTC", "2003-BTC", "4001-BTC", "5001-BTC"}},
		{"repeated codes are returned once", domain.ASSET_USD, []ledgerPostingLine{
			{debit: walletSide(ledgerAvailableBalance, source), credit: walletSide(ledgerHeldBalance, source)},
			{debit: walletSide(ledgerHeldBalance, source), credit: walletSide(ledgerHeldBalance, destination)},
			{debit: walletSide(ledgerHeldBalance, destination), credit: walletSide(ledgerAvailableBalance, destination)}},
			[]string{"2001-USD", "2003-USD"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := postingLedgerAccountCodes(test.lines, test.assetCode)

			if got == nil || !slices.Equal(got, test.want) {
				t.Fatalf("codes = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestBuildLedgerEntriesCases(t *testing.T) {
	tests := []struct {
		name            string
		transactionType domain.TransactionType
		assetType       domain.AssetType
		assetCode       domain.AssetCode
		withSource      bool
		withDestination bool
		amount          int64
		want            []string // direction, account code and wallet of each entry, in sequence order
	}{
		{"deposit of a backed asset", domain.TRANSACTION_DEPOSIT, domain.ASSET_FIAT, domain.ASSET_BRL, false, true, 100,
			[]string{"DEBIT 1001-BRL -", "CREDIT 2001-BRL dst"}},
		{"deposit of an unbacked asset", domain.TRANSACTION_DEPOSIT, domain.ASSET_UNBACKED, domain.ASSET_POINTS, false, true, 1,
			[]string{"DEBIT 5002-POINTS -", "CREDIT 2001-POINTS dst"}},
		{"withdrawal of the largest amount", domain.TRANSACTION_WITHDRAWAL, domain.ASSET_CRYPTO, domain.ASSET_BTC, true, false, math.MaxInt64,
			[]string{"DEBIT 2001-BTC src", "CREDIT 1001-BTC -"}},
		{"transfer posts six entries through the hold accounts", domain.TRANSACTION_TRANSFER, domain.ASSET_FIAT, domain.ASSET_USD, true, true, 50,
			[]string{"DEBIT 2001-USD src", "CREDIT 2003-USD src", "DEBIT 2003-USD src", "CREDIT 2003-USD dst", "DEBIT 2003-USD dst", "CREDIT 2001-USD dst"}},
		{"fee without revenue wallet", domain.TRANSACTION_FEE, domain.ASSET_FIAT, domain.ASSET_EUR, true, false, 7,
			[]string{"DEBIT 2001-EUR src", "CREDIT 4001-EUR -"}},
		{"reserve", domain.TRANSACTION_RESERVE, domain.ASSET_CRYPTO, domain.ASSET_ETH, true, false, 10,
			[]string{"DEBIT 2001-ETH src", "CREDIT 2002-ETH src"}},
		{"release", domain.TRANSACTION_RELEASE, domain.ASSET_CRYPTO, domain.ASSET_ETH, true, false, 10,
			[]string{"DEBIT 2002-ETH src", "CREDIT 2001-ETH src"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := newTestLedgerAsset(test.assetType, test.assetCode)
			accounts := newTestLedgerAccountsByCode(t, asset)
			wantAccounts := snapshotLedgerAccounts(accounts)
			source, destination := newTestPostingWallets(test.withSource, test.withDestination)
			wantSource, wantDestination := *source, *destination
			lines, err := buildPostingLines(test.transactionType, test.assetType, walletIf(source, test.withSource), walletIf(destination, test.withDestination))
			if err != nil {
				t.Fatal(err)
			}

			entries, err := buildLedgerEntries(testLedgerTransactionID, asset, test.amount, lines, accounts)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(entries) != len(test.want) {
				t.Fatalf("entries = %d, want %d", len(entries), len(test.want))
			}
			ids := make(map[string]bool)
			for index, entry := range entries {
				got := string(entry.Direction) + " " + entry.LedgerAccount.Code + " " + walletLabel(entry.WalletID, source, destination)
				if got != test.want[index] {
					t.Fatalf("entry %d = %q, want %q", index+1, got, test.want[index])
				}
				if entry.Sequence != int64(index+1) {
					t.Fatalf("entry %d sequence = %d, want %d", index+1, entry.Sequence, index+1)
				}
				if entry.Amount != test.amount || entry.AssetID != asset.ID || entry.LedgerTransactionID != testLedgerTransactionID {
					t.Fatalf("entry %d = amount %d asset %s transaction %s, want %d %s %s",
						index+1, entry.Amount, entry.AssetID, entry.LedgerTransactionID, test.amount, asset.ID, testLedgerTransactionID)
				}
				if entry.LedgerAccount != accounts[entry.LedgerAccount.Code] || entry.LedgerAccountID != entry.LedgerAccount.ID {
					t.Fatalf("entry %d does not reference the ledger account %s of the map", index+1, entry.LedgerAccount.Code)
				}
				if _, err := uuid.Parse(entry.ID); err != nil || ids[entry.ID] {
					t.Fatalf("entry %d has an invalid or repeated ID %q", index+1, entry.ID)
				}
				ids[entry.ID] = true

				isBalanceAccount := strings.HasPrefix(entry.LedgerAccount.Code, "2001-") ||
					strings.HasPrefix(entry.LedgerAccount.Code, "2002-") || strings.HasPrefix(entry.LedgerAccount.Code, "2003-")
				if isBalanceAccount != (entry.WalletID != nil) {
					t.Fatalf("entry %d of account %s has wallet %v, want a wallet only in the 2001, 2002 and 2003 accounts",
						index+1, entry.LedgerAccount.Code, entry.WalletID)
				}
				if entry.WalletID != nil && (entry.WalletID == &source.ID || entry.WalletID == &destination.ID) {
					t.Fatalf("entry %d shares its wallet id pointer with the wallet", index+1)
				}
			}

			if err := validateLedgerEntries(entries); err != nil {
				t.Fatalf("built entries are not valid: %v", err)
			}
			assertLedgerAccountsUnchanged(t, accounts, wantAccounts)
			assertWalletValue(t, "source", source, test.withSource, wantSource)
			assertWalletValue(t, "destination", destination, test.withDestination, wantDestination)
		})
	}
}

func TestBuildLedgerEntriesDoesNotShareWalletIDWithWallet(t *testing.T) {
	asset := newTestLedgerAsset(domain.ASSET_FIAT, domain.ASSET_BRL)
	accounts := newTestLedgerAccountsByCode(t, asset)
	source, destination := newTestPostingWallets(true, true)
	lines, err := buildPostingLines(domain.TRANSACTION_TRANSFER, asset.Type, source, destination)
	if err != nil {
		t.Fatal(err)
	}

	entries, err := buildLedgerEntries(testLedgerTransactionID, asset, 10, lines, accounts)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		*entry.WalletID = "changed"
	}

	if source.ID != "source" || destination.ID != "destination" {
		t.Fatalf("wallet ids changed through the entries: source=%q destination=%q", source.ID, destination.ID)
	}
}

func TestBuildLedgerEntriesWithoutLinesReturnsNoEntries(t *testing.T) {
	asset := newTestLedgerAsset(domain.ASSET_FIAT, domain.ASSET_BRL)
	accounts := newTestLedgerAccountsByCode(t, asset)

	for name, lines := range map[string][]ledgerPostingLine{"nil lines": nil, "empty lines": {}} {
		t.Run(name, func(t *testing.T) {
			entries, err := buildLedgerEntries(testLedgerTransactionID, asset, 10, lines, accounts)

			if err != nil || entries == nil || len(entries) != 0 {
				t.Fatalf("entries = %#v, error = %v, want empty entries and no error", entries, err)
			}
		})
	}
}

// # Failures
func TestBuildLedgerEntriesRejectsMissingLedgerAccounts(t *testing.T) {
	tests := []struct {
		name     string
		accounts func(accounts map[string]*domain.LedgerAccount) map[string]*domain.LedgerAccount
	}{
		{"nil map", func(map[string]*domain.LedgerAccount) map[string]*domain.LedgerAccount { return nil }},
		{"empty map", func(map[string]*domain.LedgerAccount) map[string]*domain.LedgerAccount {
			return map[string]*domain.LedgerAccount{}
		}},
		{"missing debit account", func(accounts map[string]*domain.LedgerAccount) map[string]*domain.LedgerAccount {
			delete(accounts, "1001-BRL")
			return accounts
		}},
		{"missing credit account", func(accounts map[string]*domain.LedgerAccount) map[string]*domain.LedgerAccount {
			delete(accounts, "2001-BRL")
			return accounts
		}},
		{"nil account in the map", func(accounts map[string]*domain.LedgerAccount) map[string]*domain.LedgerAccount {
			accounts["2001-BRL"] = nil
			return accounts
		}},
		{"accounts of another asset", func(map[string]*domain.LedgerAccount) map[string]*domain.LedgerAccount {
			return newTestLedgerAccountsByCode(t, newTestLedgerAsset(domain.ASSET_FIAT, domain.ASSET_USD))
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := newTestLedgerAsset(domain.ASSET_FIAT, domain.ASSET_BRL)
			accounts := test.accounts(newTestLedgerAccountsByCode(t, asset))
			wantAccounts := snapshotLedgerAccounts(accounts)
			_, destination := newTestPostingWallets(false, true)
			lines, err := buildPostingLines(domain.TRANSACTION_DEPOSIT, asset.Type, nil, destination)
			if err != nil {
				t.Fatal(err)
			}

			entries, err := buildLedgerEntries(testLedgerTransactionID, asset, 10, lines, accounts)

			if !errors.Is(err, ErrLedgerNotConfigured) {
				t.Fatalf("expected ErrLedgerNotConfigured, got %v", err)
			}
			if errors.Is(err, ErrInvalidTransaction) {
				t.Fatalf("a ledger configuration failure must not be an invalid transaction: %v", err)
			}
			if entries != nil {
				t.Fatalf("entries = %v, want none after a failure", entries)
			}
			assertLedgerAccountsUnchanged(t, accounts, wantAccounts)
		})
	}
}

func TestBuildLedgerEntriesRejectsInvalidLedgerAccounts(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domain.LedgerAccount)
	}{
		{"credit direction in an asset account", func(a *domain.LedgerAccount) { a.NormalBalanceDirection = domain.LEDGER_ACCOUNT_CREDIT }},
		{"unknown type", func(a *domain.LedgerAccount) { a.Type = "INCOME" }},
		{"unknown status", func(a *domain.LedgerAccount) { a.Status = "CLOSED" }},
		{"empty name", func(a *domain.LedgerAccount) { a.Name = "" }},
		{"invalid asset id", func(a *domain.LedgerAccount) { a.AssetID = "BRL" }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := newTestLedgerAsset(domain.ASSET_FIAT, domain.ASSET_BRL)
			accounts := newTestLedgerAccountsByCode(t, asset)
			test.change(accounts["1001-BRL"])
			wantAccounts := snapshotLedgerAccounts(accounts)
			_, destination := newTestPostingWallets(false, true)
			lines, err := buildPostingLines(domain.TRANSACTION_DEPOSIT, asset.Type, nil, destination)
			if err != nil {
				t.Fatal(err)
			}

			entries, err := buildLedgerEntries(testLedgerTransactionID, asset, 10, lines, accounts)

			if !errors.Is(err, ErrLedgerNotConfigured) || !errors.Is(err, ErrInvalidLedgerAccount) {
				t.Fatalf("expected ErrLedgerNotConfigured wrapping ErrInvalidLedgerAccount, got %v", err)
			}
			if entries != nil {
				t.Fatalf("entries = %v, want none after a failure", entries)
			}
			assertLedgerAccountsUnchanged(t, accounts, wantAccounts)
		})
	}
}

// NOTE - buildLedgerEntries only checks the account itself; the status and the asset of the account are checked by validateLedgerEntries
func TestBuildLedgerEntriesLeavesAccountStatusAndAssetToEntriesValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domain.LedgerAccount)
	}{
		{"inactive account", func(a *domain.LedgerAccount) { a.Status = domain.LEDGER_ACCOUNT_INACTIVE }},
		{"account of another asset", func(a *domain.LedgerAccount) { a.AssetID = testLedgerOtherAssetID }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := newTestLedgerAsset(domain.ASSET_FIAT, domain.ASSET_BRL)
			accounts := newTestLedgerAccountsByCode(t, asset)
			test.change(accounts["2001-BRL"])
			_, destination := newTestPostingWallets(false, true)
			lines, err := buildPostingLines(domain.TRANSACTION_DEPOSIT, asset.Type, nil, destination)
			if err != nil {
				t.Fatal(err)
			}

			entries, err := buildLedgerEntries(testLedgerTransactionID, asset, 10, lines, accounts)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if err := validateLedgerEntries(entries); !errors.Is(err, ErrInvalidLedgerEntry) {
				t.Fatalf("expected ErrInvalidLedgerEntry, got %v", err)
			}
		})
	}
}

// # Main Flux
func TestBuildReversalEntriesCases(t *testing.T) {
	tests := []struct {
		name            string
		transactionType domain.TransactionType
		assetType       domain.AssetType
		assetCode       domain.AssetCode
		withSource      bool
		withDestination bool
	}{
		{"deposit", domain.TRANSACTION_DEPOSIT, domain.ASSET_FIAT, domain.ASSET_BRL, false, true},
		{"withdrawal", domain.TRANSACTION_WITHDRAWAL, domain.ASSET_CRYPTO, domain.ASSET_BTC, true, false},
		{"transfer", domain.TRANSACTION_TRANSFER, domain.ASSET_FIAT, domain.ASSET_USD, true, true},
		{"unbacked sale", domain.TRANSACTION_SALE, domain.ASSET_UNBACKED, domain.ASSET_POINTS, false, true},
		{"hold", domain.TRANSACTION_HOLD, domain.ASSET_FIAT, domain.ASSET_EUR, true, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			original := newTestPostedEntries(t, test.transactionType, test.assetType, test.assetCode, test.withSource, test.withDestination)
			wantOriginal := snapshotLedgerEntries(original)
			reversalTransactionID := uuid.NewString()

			entries := buildReversalEntries(reversalTransactionID, original)

			if len(entries) != len(original) {
				t.Fatalf("reversal entries = %d, want %d", len(entries), len(original))
			}
			originalIDs := make(map[string]bool)
			for _, entry := range original {
				originalIDs[entry.ID] = true
			}
			ids := make(map[string]bool)
			for index, entry := range entries {
				mirrored := original[len(original)-1-index]
				wantDirection := domain.LEDGER_ACCOUNT_DEBIT
				if mirrored.Direction == domain.LEDGER_ACCOUNT_DEBIT {
					wantDirection = domain.LEDGER_ACCOUNT_CREDIT
				}
				if entry.Direction != wantDirection {
					t.Fatalf("reversal entry %d direction = %s, want %s", index+1, entry.Direction, wantDirection)
				}
				if entry.Sequence != int64(index+1) || entry.LedgerTransactionID != reversalTransactionID {
					t.Fatalf("reversal entry %d sequence/transaction = %d/%s, want %d/%s",
						index+1, entry.Sequence, entry.LedgerTransactionID, index+1, reversalTransactionID)
				}
				if entry.LedgerAccountID != mirrored.LedgerAccountID || entry.LedgerAccount != mirrored.LedgerAccount ||
					entry.AssetID != mirrored.AssetID || entry.Amount != mirrored.Amount {
					t.Fatalf("reversal entry %d = %+v, does not mirror the original entry %+v", index+1, entry, mirrored)
				}
				if (entry.WalletID == nil) != (mirrored.WalletID == nil) {
					t.Fatalf("reversal entry %d wallet = %v, want %v", index+1, entry.WalletID, mirrored.WalletID)
				}
				if entry.WalletID != nil && (*entry.WalletID != *mirrored.WalletID || entry.WalletID == mirrored.WalletID) {
					t.Fatalf("reversal entry %d must have a copy of the wallet id %q, got %q (same pointer: %v)",
						index+1, *mirrored.WalletID, *entry.WalletID, entry.WalletID == mirrored.WalletID)
				}
				if _, err := uuid.Parse(entry.ID); err != nil || ids[entry.ID] || originalIDs[entry.ID] {
					t.Fatalf("reversal entry %d has an invalid, repeated or reused ID %q", index+1, entry.ID)
				}
				ids[entry.ID] = true
			}

			if err := validateLedgerEntries(entries); err != nil {
				t.Fatalf("reversal entries are not valid: %v", err)
			}
			assertLedgerEntrySnapshots(t, "original entries", snapshotLedgerEntries(original), wantOriginal)
		})
	}
}

func TestBuildReversalEntriesOrdersBySequenceNotBySliceOrder(t *testing.T) {
	tests := []struct {
		name    string
		reorder func(entries []*domain.LedgerEntry) []*domain.LedgerEntry
	}{
		{"descending slice", func(e []*domain.LedgerEntry) []*domain.LedgerEntry { slices.Reverse(e); return e }},
		{"rotated slice", func(e []*domain.LedgerEntry) []*domain.LedgerEntry { return append(e[2:], e[:2]...) }},
		{"interleaved slice", func(e []*domain.LedgerEntry) []*domain.LedgerEntry {
			e[0], e[3], e[1], e[4] = e[3], e[0], e[4], e[1]
			return e
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ordered := newTestPostedEntries(t, domain.TRANSACTION_TRANSFER, domain.ASSET_FIAT, domain.ASSET_BRL, true, true)
			want := buildReversalEntries(testLedgerTransactionID, ordered)
			shuffled := test.reorder(slices.Clone(ordered))
			wantInput := snapshotLedgerEntries(shuffled)

			got := buildReversalEntries(testLedgerTransactionID, shuffled)

			if len(got) != len(want) {
				t.Fatalf("reversal entries = %d, want %d", len(got), len(want))
			}
			for index := range got {
				if got[index].LedgerAccountID != want[index].LedgerAccountID || got[index].Direction != want[index].Direction ||
					*got[index].WalletID != *want[index].WalletID || got[index].Sequence != int64(index+1) {
					t.Fatalf("reversal entry %d = %+v, want %+v", index+1, got[index], want[index])
				}
			}
			assertLedgerEntrySnapshots(t, "input slice", snapshotLedgerEntries(shuffled), wantInput)
		})
	}
}

func TestBuildReversalEntriesOfReversalRestoresOriginalEntries(t *testing.T) {
	original := newTestPostedEntries(t, domain.TRANSACTION_TRANSFER, domain.ASSET_CRYPTO, domain.ASSET_ETH, true, true)

	reversal := buildReversalEntries(uuid.NewString(), original)
	restored := buildReversalEntries(uuid.NewString(), reversal)

	if len(restored) != len(original) {
		t.Fatalf("restored entries = %d, want %d", len(restored), len(original))
	}
	for index := range original {
		if restored[index].LedgerAccountID != original[index].LedgerAccountID || restored[index].Direction != original[index].Direction ||
			restored[index].Amount != original[index].Amount || *restored[index].WalletID != *original[index].WalletID ||
			restored[index].Sequence != original[index].Sequence {
			t.Fatalf("restored entry %d = %+v, want %+v", index+1, restored[index], original[index])
		}
	}
}

func TestBuildReversalEntriesWithoutEntriesReturnsNoEntries(t *testing.T) {
	for name, original := range map[string][]*domain.LedgerEntry{"nil entries": nil, "empty entries": {}} {
		t.Run(name, func(t *testing.T) {
			entries := buildReversalEntries(testLedgerTransactionID, original)

			if entries == nil || len(entries) != 0 {
				t.Fatalf("entries = %#v, want empty entries", entries)
			}
		})
	}
}

// NOTE - the balance changes of the wallets must be the ones the entries post to the 2001, 2002 and 2003 accounts, for
// every transaction type, with and without the optional wallets, and in every kind of asset
func TestLedgerEntriesMatchBalanceEffectsOfEveryTransaction(t *testing.T) {
	assets := []struct {
		assetType domain.AssetType
		assetCode domain.AssetCode
	}{{domain.ASSET_FIAT, domain.ASSET_BRL}, {domain.ASSET_CRYPTO, domain.ASSET_BTC}, {domain.ASSET_UNBACKED, domain.ASSET_POINTS}}

	for _, item := range assets {
		for _, combo := range newTestPostingCombos() {
			if item.assetType == domain.ASSET_UNBACKED && !combo.unbackedSupported {
				continue
			}
			t.Run(string(item.assetType)+"/"+combo.name, func(t *testing.T) {
				asset := newTestLedgerAsset(item.assetType, item.assetCode)
				accounts := newTestLedgerAccountsByCode(t, asset)
				source, destination := newTestFundedWallets(asset, combo)
				before := snapshotWalletBalances(source, destination)
				transaction := testTransaction(combo.transactionType, 50, source, destination)
				transaction.Asset = asset
				if err := validateTransaction(transaction); err != nil {
					t.Fatalf("transaction is not valid: %v", err)
				}

				lines, err := buildPostingLines(combo.transactionType, asset.Type, source, destination)
				if err != nil {
					t.Fatal(err)
				}
				entries, err := buildLedgerEntries(testLedgerTransactionID, asset, transaction.Amount, lines, accounts)
				if err != nil {
					t.Fatal(err)
				}
				if err := validateLedgerEntries(entries); err != nil {
					t.Fatalf("entries are not valid: %v", err)
				}
				if err := applyTransaction(transaction); err != nil {
					t.Fatal(err)
				}

				assertBalanceDeltaMatchesEntries(t, "source", source, before["source"], entries)
				assertBalanceDeltaMatchesEntries(t, "destination", destination, before["destination"], entries)
			})
		}
	}
}

// NOTE - the entries of a reversal must have the same effect on the wallets as the balance effect of the reversal, and
// together with the entries of the original transaction they must leave every account and wallet at zero
func TestReversalEntriesMatchBalanceEffectsOfEveryReversibleTransaction(t *testing.T) {
	assets := []struct {
		assetType domain.AssetType
		assetCode domain.AssetCode
	}{{domain.ASSET_FIAT, domain.ASSET_BRL}, {domain.ASSET_CRYPTO, domain.ASSET_BTC}, {domain.ASSET_UNBACKED, domain.ASSET_POINTS}}

	for _, item := range assets {
		for _, combo := range newTestPostingCombos() {
			if item.assetType == domain.ASSET_UNBACKED && !combo.unbackedSupported {
				continue
			}
			t.Run(string(item.assetType)+"/"+combo.name, func(t *testing.T) {
				asset := newTestLedgerAsset(item.assetType, item.assetCode)
				accounts := newTestLedgerAccountsByCode(t, asset)
				source, destination := newTestFundedWallets(asset, combo)
				origin := testTransaction(combo.transactionType, 50, source, destination)
				origin.Asset = asset
				lines, err := buildPostingLines(combo.transactionType, asset.Type, source, destination)
				if err != nil {
					t.Fatal(err)
				}
				originalEntries, err := buildLedgerEntries(testLedgerTransactionID, asset, origin.Amount, lines, accounts)
				if err != nil {
					t.Fatal(err)
				}
				if err := applyTransaction(origin); err != nil {
					t.Fatal(err)
				}
				origin.Status = domain.TRANSACTION_COMPLETED
				afterOrigin := snapshotWalletBalances(source, destination)

				reversal := testReversal(origin, source, destination)
				reversal.Asset = asset
				if err := validateTransaction(reversal); err != nil {
					t.Fatalf("reversal is not valid: %v", err)
				}
				reversalEntries := buildReversalEntries(uuid.NewString(), originalEntries)
				if err := validateLedgerEntries(reversalEntries); err != nil {
					t.Fatalf("reversal entries are not valid: %v", err)
				}
				if err := applyTransaction(reversal); err != nil {
					t.Fatal(err)
				}

				assertBalanceDeltaMatchesEntries(t, "source", source, afterOrigin["source"], reversalEntries)
				assertBalanceDeltaMatchesEntries(t, "destination", destination, afterOrigin["destination"], reversalEntries)
				assertEntriesNetToZero(t, append(slices.Clone(originalEntries), reversalEntries...))
			})
		}
	}
}

func TestBuildAssetLedgerAccountsRejectsInvalidAssets(t *testing.T) {
	tests := []struct {
		name         string
		asset        func() *domain.Asset
		wantSentinel error
	}{
		{"nil asset", func() *domain.Asset { return nil }, ErrInvalidAsset},
		{"asset without id", func() *domain.Asset {
			asset := newTestLedgerAsset(domain.ASSET_FIAT, domain.ASSET_BRL)
			asset.ID = ""
			return asset
		}, ErrInvalidLedgerAccount},
		{"asset with an id that is not a UUID", func() *domain.Asset {
			asset := newTestLedgerAsset(domain.ASSET_UNBACKED, domain.ASSET_POINTS)
			asset.ID = "points"
			return asset
		}, ErrInvalidLedgerAccount},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := test.asset()
			var want domain.Asset
			if asset != nil {
				want = *asset
			}

			accounts, err := buildAssetLedgerAccounts(asset)

			if !errors.Is(err, test.wantSentinel) {
				t.Fatalf("expected %v, got %v", test.wantSentinel, err)
			}
			if accounts != nil {
				t.Fatalf("accounts = %v, want none after a failure", accounts)
			}
			if asset != nil && *asset != want {
				t.Fatalf("asset changed: got %+v, want %+v", *asset, want)
			}
		})
	}
}

// NOTE - an asset of an unknown type matches no base account of the chart, so it has no ledger accounts
func TestBuildAssetLedgerAccountsOfUnknownAssetTypeHasNoAccounts(t *testing.T) {
	for _, assetType := range []domain.AssetType{"", "COMMODITY", "fiat"} {
		t.Run(string(assetType), func(t *testing.T) {
			asset := newTestLedgerAsset(assetType, "XAU")

			accounts, err := buildAssetLedgerAccounts(asset)

			if err != nil || len(accounts) != 0 {
				t.Fatalf("accounts = %v, error = %v, want no accounts and no error", accounts, err)
			}
		})
	}
}

// helpers
type testPostingCombo struct {
	name              string
	transactionType   domain.TransactionType
	withSource        bool
	withDestination   bool
	unbackedSupported bool // false when the posting of the type is rejected for unbacked assets
}

// newTestPostingCombos returns every valid combination of transaction type and optional wallets
func newTestPostingCombos() []testPostingCombo {
	return []testPostingCombo{
		{"deposit", domain.TRANSACTION_DEPOSIT, false, true, true},
		{"withdrawal", domain.TRANSACTION_WITHDRAWAL, true, false, false},
		{"transfer", domain.TRANSACTION_TRANSFER, true, true, true},
		{"yield into a wallet", domain.TRANSACTION_YIELD, false, true, true},
		{"yield generated by another wallet", domain.TRANSACTION_YIELD, true, true, true},
		{"sale without buyer", domain.TRANSACTION_SALE, false, true, true},
		{"sale with buyer", domain.TRANSACTION_SALE, true, true, true},
		{"fee without revenue wallet", domain.TRANSACTION_FEE, true, false, false},
		{"fee with revenue wallet", domain.TRANSACTION_FEE, true, true, true},
		{"purchase without seller", domain.TRANSACTION_PURCHASE, true, false, true},
		{"purchase with seller", domain.TRANSACTION_PURCHASE, true, true, true},
		{"reserve", domain.TRANSACTION_RESERVE, true, false, true},
		{"release", domain.TRANSACTION_RELEASE, true, false, true},
		{"hold", domain.TRANSACTION_HOLD, true, false, true},
		{"unhold", domain.TRANSACTION_UNHOLD, true, false, true},
	}
}

func newTestLedgerAsset(assetType domain.AssetType, code domain.AssetCode) *domain.Asset {
	return &domain.Asset{ID: uuid.NewString(), Name: string(code), Type: assetType, Status: domain.ASSET_ACTIVE, Code: code}
}

func newTestLedgerAccountsByCode(t *testing.T, asset *domain.Asset) map[string]*domain.LedgerAccount {
	t.Helper()
	accounts, err := buildAssetLedgerAccounts(asset)
	if err != nil {
		t.Fatal(err)
	}
	accountsByCode := make(map[string]*domain.LedgerAccount, len(accounts))
	for _, account := range accounts {
		accountsByCode[account.Code] = account
	}
	return accountsByCode
}

// newTestPostingWallets returns the source and destination wallets (always allocated, so the test can check them after the call)
func newTestPostingWallets(withSource bool, withDestination bool) (*domain.Wallet, *domain.Wallet) {
	source := &domain.Wallet{ID: "source", Type: domain.WALLET_SAVINGS, Status: domain.WALLET_ACTIVE, FreeBalance: 100, ReservedBalance: 20, HoldBalance: 10}
	destination := &domain.Wallet{ID: "destination", Type: domain.WALLET_SAVINGS, Status: domain.WALLET_ACTIVE, FreeBalance: 5, ReservedBalance: 6, HoldBalance: 7}
	return source, destination
}

// walletIf returns the wallet when it takes part in the transaction and nil otherwise
func walletIf(wallet *domain.Wallet, takesPart bool) *domain.Wallet {
	if !takesPart {
		return nil
	}
	return wallet
}

func newTestFundedWallets(asset *domain.Asset, combo testPostingCombo) (*domain.Wallet, *domain.Wallet) {
	funds := &balances{free: 1000, reserved: 1000, hold: 1000}
	var source, destination *domain.Wallet
	if combo.withSource {
		source = newTestWallet("source", domain.WALLET_SAVINGS, funds)
		source.AssetID = asset.ID
	}
	if combo.withDestination {
		destination = newTestWallet("destination", domain.WALLET_SAVINGS, funds)
		destination.AssetID = asset.ID
	}
	return source, destination
}

func snapshotWalletBalances(source *domain.Wallet, destination *domain.Wallet) map[string]balances {
	snapshot := make(map[string]balances)
	for key, wallet := range map[string]*domain.Wallet{"source": source, "destination": destination} {
		if wallet != nil {
			snapshot[key] = balances{free: wallet.FreeBalance, reserved: wallet.ReservedBalance, hold: wallet.HoldBalance}
		}
	}
	return snapshot
}

// newTestPostedEntries returns the entries posted for a transaction, as they are read back from the database
func newTestPostedEntries(
	t *testing.T,
	transactionType domain.TransactionType,
	assetType domain.AssetType,
	assetCode domain.AssetCode,
	withSource bool,
	withDestination bool,
) []*domain.LedgerEntry {
	t.Helper()
	asset := newTestLedgerAsset(assetType, assetCode)
	source, destination := newTestPostingWallets(withSource, withDestination)
	lines, err := buildPostingLines(transactionType, assetType, walletIf(source, withSource), walletIf(destination, withDestination))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := buildLedgerEntries(testLedgerTransactionID, asset, 50, lines, newTestLedgerAccountsByCode(t, asset))
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

// describePostingLines renders each line as "debit>credit", where a side is its base account followed by @src or @dst
// when it carries the source or the destination wallet
func describePostingLines(lines []ledgerPostingLine, source *domain.Wallet, destination *domain.Wallet) []string {
	describeSide := func(side ledgerPostingSide) string {
		switch {
		case side.wallet == nil:
			return side.base
		case side.wallet == source:
			return side.base + "@src"
		case side.wallet == destination:
			return side.base + "@dst"
		default:
			return side.base + "@unknown"
		}
	}

	described := make([]string, 0, len(lines))
	for _, line := range lines {
		described = append(described, describeSide(line.debit)+">"+describeSide(line.credit))
	}
	return described
}

func walletLabel(walletID *string, source *domain.Wallet, destination *domain.Wallet) string {
	switch {
	case walletID == nil:
		return "-"
	case *walletID == source.ID:
		return "src"
	case *walletID == destination.ID:
		return "dst"
	default:
		return "unknown"
	}
}

func assertWalletValue(t *testing.T, label string, wallet *domain.Wallet, takesPart bool, want domain.Wallet) {
	t.Helper()
	if !takesPart {
		return
	}
	if *wallet != want {
		t.Fatalf("%s wallet changed: got %+v, want %+v", label, *wallet, want)
	}
}

type ledgerEntrySnapshot struct {
	id, ledgerTransactionID, accountID, assetID, walletID string
	hasWallet                                             bool
	amount, sequence                                      int64
	direction                                             domain.LedgerBalanceDirection
}

func snapshotLedgerEntries(entries []*domain.LedgerEntry) []ledgerEntrySnapshot {
	snapshots := make([]ledgerEntrySnapshot, 0, len(entries))
	for _, entry := range entries {
		snapshot := ledgerEntrySnapshot{
			id: entry.ID, ledgerTransactionID: entry.LedgerTransactionID, accountID: entry.LedgerAccountID, assetID: entry.AssetID,
			amount: entry.Amount, sequence: entry.Sequence, direction: entry.Direction,
		}
		if entry.WalletID != nil {
			snapshot.hasWallet, snapshot.walletID = true, *entry.WalletID
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots
}

func assertLedgerEntrySnapshots(t *testing.T, label string, got []ledgerEntrySnapshot, want []ledgerEntrySnapshot) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s changed: got %+v, want %+v", label, got, want)
	}
}

func snapshotLedgerAccounts(accounts map[string]*domain.LedgerAccount) map[string]domain.LedgerAccount {
	snapshot := make(map[string]domain.LedgerAccount, len(accounts))
	for code, account := range accounts {
		if account != nil {
			snapshot[code] = *account
		}
	}
	return snapshot
}

func assertLedgerAccountsUnchanged(t *testing.T, accounts map[string]*domain.LedgerAccount, want map[string]domain.LedgerAccount) {
	t.Helper()
	for code, wantAccount := range want {
		if accounts[code] == nil || *accounts[code] != wantAccount {
			t.Fatalf("ledger account %s changed: got %+v, want %+v", code, accounts[code], wantAccount)
		}
	}
}

// ledgerWalletBalanceDelta is the change of the balances of the wallet posted by the entries: the 2001, 2002 and 2003
// accounts are liabilities, so a credit increases the balance and a debit decreases it
func ledgerWalletBalanceDelta(t *testing.T, entries []*domain.LedgerEntry, wallet *domain.Wallet) balances {
	t.Helper()
	var delta balances
	for _, entry := range entries {
		if entry.WalletID == nil || *entry.WalletID != wallet.ID {
			continue
		}
		signedAmount := entry.Amount
		if entry.Direction == domain.LEDGER_ACCOUNT_DEBIT {
			signedAmount = -entry.Amount
		}
		switch {
		case strings.HasPrefix(entry.LedgerAccount.Code, ledgerAvailableBalance+"-"):
			delta.free += signedAmount
		case strings.HasPrefix(entry.LedgerAccount.Code, ledgerReservedBalance+"-"):
			delta.reserved += signedAmount
		case strings.HasPrefix(entry.LedgerAccount.Code, ledgerHeldBalance+"-"):
			delta.hold += signedAmount
		default:
			t.Fatalf("entry %d of account %s carries a wallet, only 2001, 2002 and 2003 accounts may", entry.Sequence, entry.LedgerAccount.Code)
		}
	}
	return delta
}

func assertBalanceDeltaMatchesEntries(t *testing.T, label string, wallet *domain.Wallet, before balances, entries []*domain.LedgerEntry) {
	t.Helper()
	if wallet == nil {
		for _, entry := range entries {
			if entry.WalletID != nil && *entry.WalletID == label {
				t.Fatalf("entry %d carries the %s wallet, which does not take part in the transaction", entry.Sequence, label)
			}
		}
		return
	}

	got := balances{free: wallet.FreeBalance - before.free, reserved: wallet.ReservedBalance - before.reserved, hold: wallet.HoldBalance - before.hold}
	want := ledgerWalletBalanceDelta(t, entries, wallet)
	if got != want {
		t.Fatalf("%s balance change = %+v, entries post %+v", label, got, want)
	}
}

// assertEntriesNetToZero checks that debits and credits cancel out for each pair of account and wallet
func assertEntriesNetToZero(t *testing.T, entries []*domain.LedgerEntry) {
	t.Helper()
	net := make(map[string]int64)
	for _, entry := range entries {
		key := entry.LedgerAccount.Code
		if entry.WalletID != nil {
			key += "|" + *entry.WalletID
		}
		if entry.Direction == domain.LEDGER_ACCOUNT_DEBIT {
			net[key] -= entry.Amount
		} else {
			net[key] += entry.Amount
		}
	}
	for key, value := range net {
		if value != 0 {
			t.Fatalf("account %s nets %d after the transaction and its reversal, want 0", key, value)
		}
	}
}
