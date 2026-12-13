package services

import (
	"fmt"
	"sort"

	"github.com/google/uuid"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

// Base codes of the chart of accounts (see docs/chart-of-accounts.md); the code of an account is BASE-ASSETCODE
const (
	// Funds the platform keeps in custody
	ledgerPlatformReserves = "1001"
	// Free balance of the wallets
	ledgerAvailableBalance = "2001"
	// Reserved balance of the wallets
	ledgerReservedBalance = "2002"
	// Hold balance of the wallets
	ledgerHeldBalance = "2003"
	// Bridge account of the conversions between assets
	ledgerAssetConversion = "3101"
	// Fees charged to the wallets
	ledgerFeeRevenue = "4001"
	// Yields paid to the wallets
	ledgerYieldExpense = "5001"
	// Issuing of points (unbacked assets)
	ledgerPointsExpense = "5002"
)

type ledgerBaseAccount struct {
	code        string
	name        string
	accountType domain.LedgerAccountType
	assetTypes  []domain.AssetType // asset types where the account exists
}

var (
	backedAssetTypes   = []domain.AssetType{domain.ASSET_FIAT, domain.ASSET_CRYPTO}
	unbackedAssetTypes = []domain.AssetType{domain.ASSET_UNBACKED}
	allAssetTypes      = []domain.AssetType{domain.ASSET_FIAT, domain.ASSET_CRYPTO, domain.ASSET_UNBACKED}
)

// ledgerBaseAccounts is the read-only definition of the chart of accounts created for each asset; the names are the ones
// registered by the seed (in Portuguese)
var ledgerBaseAccounts = []ledgerBaseAccount{
	{ledgerPlatformReserves, "Reservas da plataforma", domain.LEDGER_ACCOUNT_ASSET, backedAssetTypes},
	{ledgerAvailableBalance, "Saldo disponível dos usuários", domain.LEDGER_ACCOUNT_LIABILITY, allAssetTypes},
	{ledgerReservedBalance, "Saldo reservado dos usuários", domain.LEDGER_ACCOUNT_LIABILITY, allAssetTypes},
	{ledgerHeldBalance, "Saldo retido dos usuários", domain.LEDGER_ACCOUNT_LIABILITY, allAssetTypes},
	{ledgerAssetConversion, "Conversão de ativos", domain.LEDGER_ACCOUNT_EQUITY, allAssetTypes},
	{ledgerFeeRevenue, "Receita com tarifas", domain.LEDGER_ACCOUNT_REVENUE, backedAssetTypes},
	{ledgerYieldExpense, "Despesas com rendimentos", domain.LEDGER_ACCOUNT_EXPENSE, backedAssetTypes},
	{ledgerPointsExpense, "Despesas com programa de pontos", domain.LEDGER_ACCOUNT_EXPENSE, unbackedAssetTypes},
}

func isBackedAsset(assetType domain.AssetType) bool {
	return assetType == domain.ASSET_FIAT || assetType == domain.ASSET_CRYPTO
}

func ledgerAccountCode(base string, assetCode domain.AssetCode) string {
	return fmt.Sprintf("%s-%s", base, assetCode)
}

// buildAssetLedgerAccounts builds the ledger accounts of the chart of accounts that exist for the asset (it must have
// its ID filled), all ACTIVE and validated
func buildAssetLedgerAccounts(asset *domain.Asset) ([]*domain.LedgerAccount, error) {
	if asset == nil {
		return nil, &assetValidationError{message: "asset is required"}
	}

	accounts := make([]*domain.LedgerAccount, 0, len(ledgerBaseAccounts))
	for _, base := range ledgerBaseAccounts {
		isAvailable := false
		for _, assetType := range base.assetTypes {
			isAvailable = isAvailable || assetType == asset.Type
		}
		if !isAvailable {
			continue
		}

		account := &domain.LedgerAccount{
			ID:                     uuid.NewString(),
			Type:                   base.accountType,
			Status:                 domain.LEDGER_ACCOUNT_ACTIVE,
			NormalBalanceDirection: ledgerAccountNormalDirections[base.accountType],
			Name:                   fmt.Sprintf("%s (%s)", base.name, asset.Code),
			Code:                   ledgerAccountCode(base.code, asset.Code),
			AssetID:                asset.ID,
		}
		if err := validateLedgerAccount(account); err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}

	return accounts, nil
}

// ledgerPostingSide is one side of a posting line: the base account and, for the accounts of the users' balances, the wallet
type ledgerPostingSide struct {
	base   string
	wallet *domain.Wallet
}

// ledgerPostingLine is one balanced movement: a debit and a credit of the same amount
type ledgerPostingLine struct {
	debit  ledgerPostingSide
	credit ledgerPostingSide
}

func platformSide(base string) ledgerPostingSide {
	return ledgerPostingSide{base: base}
}

func walletSide(base string, wallet *domain.Wallet) ledgerPostingSide {
	return ledgerPostingSide{base: base, wallet: wallet}
}

// buildPostingLines returns the movements that mirror how applyBalanceEffect changes the balances of the wallets
// (REVERSAL is not handled here, since it inverts the entries of the original transaction)
func buildPostingLines(
	transactionType domain.TransactionType,
	assetType domain.AssetType,
	source *domain.Wallet,
	destination *domain.Wallet,
) ([]ledgerPostingLine, error) {
	isBacked := isBackedAsset(assetType)
	issuingAccount := ledgerYieldExpense
	depositCounterpart := ledgerPlatformReserves
	if !isBacked {
		issuingAccount = ledgerPointsExpense
		depositCounterpart = ledgerPointsExpense
	}
	unsupported := &transactionValidationError{message: fmt.Sprintf(
		"%s of an unbacked asset has no counterpart ledger account", transactionType)}

	switch transactionType {
	case domain.TRANSACTION_DEPOSIT:
		if err := requirePostingWallet(destination, "destination"); err != nil {
			return nil, err
		}
		return []ledgerPostingLine{{debit: platformSide(depositCounterpart), credit: walletSide(ledgerAvailableBalance, destination)}}, nil
	case domain.TRANSACTION_YIELD:
		if err := requirePostingWallet(destination, "destination"); err != nil {
			return nil, err
		}
		return []ledgerPostingLine{{debit: platformSide(issuingAccount), credit: walletSide(ledgerAvailableBalance, destination)}}, nil
	case domain.TRANSACTION_WITHDRAWAL:
		if !isBacked {
			return nil, unsupported
		}
		if err := requirePostingWallet(source, "source"); err != nil {
			return nil, err
		}
		return []ledgerPostingLine{{debit: walletSide(ledgerAvailableBalance, source), credit: platformSide(ledgerPlatformReserves)}}, nil
	case domain.TRANSACTION_TRANSFER:
		return buildTransferPostingLines(source, destination)
	case domain.TRANSACTION_FEE, domain.TRANSACTION_PURCHASE:
		if destination != nil {
			return buildTransferPostingLines(source, destination)
		}
		counterpart := ledgerAssetConversion
		if transactionType == domain.TRANSACTION_FEE {
			counterpart = ledgerFeeRevenue
			if !isBacked {
				return nil, unsupported
			}
		}
		if err := requirePostingWallet(source, "source"); err != nil {
			return nil, err
		}
		return []ledgerPostingLine{{debit: walletSide(ledgerAvailableBalance, source), credit: platformSide(counterpart)}}, nil
	case domain.TRANSACTION_SALE:
		if source != nil {
			return buildTransferPostingLines(source, destination)
		}
		if err := requirePostingWallet(destination, "destination"); err != nil {
			return nil, err
		}
		return []ledgerPostingLine{{debit: platformSide(ledgerAssetConversion), credit: walletSide(ledgerAvailableBalance, destination)}}, nil
	case domain.TRANSACTION_RESERVE:
		return buildBalanceStatePostingLines(source, ledgerAvailableBalance, ledgerReservedBalance)
	case domain.TRANSACTION_RELEASE:
		return buildBalanceStatePostingLines(source, ledgerReservedBalance, ledgerAvailableBalance)
	case domain.TRANSACTION_HOLD:
		return buildBalanceStatePostingLines(source, ledgerAvailableBalance, ledgerHeldBalance)
	case domain.TRANSACTION_UNHOLD:
		return buildBalanceStatePostingLines(source, ledgerHeldBalance, ledgerAvailableBalance)
	default:
		return nil, &transactionValidationError{message: fmt.Sprintf("transaction type %q has no ledger posting", transactionType)}
	}
}

// buildTransferPostingLines mirrors transferFreeBalance: source free -> source hold -> destination hold -> destination free
func buildTransferPostingLines(source *domain.Wallet, destination *domain.Wallet) ([]ledgerPostingLine, error) {
	if err := requirePostingWallet(source, "source"); err != nil {
		return nil, err
	}
	if err := requirePostingWallet(destination, "destination"); err != nil {
		return nil, err
	}

	return []ledgerPostingLine{
		{debit: walletSide(ledgerAvailableBalance, source), credit: walletSide(ledgerHeldBalance, source)},
		{debit: walletSide(ledgerHeldBalance, source), credit: walletSide(ledgerHeldBalance, destination)},
		{debit: walletSide(ledgerHeldBalance, destination), credit: walletSide(ledgerAvailableBalance, destination)},
	}, nil
}

func buildBalanceStatePostingLines(wallet *domain.Wallet, debitBase string, creditBase string) ([]ledgerPostingLine, error) {
	if err := requirePostingWallet(wallet, "source"); err != nil {
		return nil, err
	}
	return []ledgerPostingLine{{debit: walletSide(debitBase, wallet), credit: walletSide(creditBase, wallet)}}, nil
}

func requirePostingWallet(wallet *domain.Wallet, side string) error {
	if err := requireWallet(wallet, side); err != nil {
		return &transactionValidationError{message: err.Error()}
	}
	return nil
}

// postingLedgerAccountCodes returns the sorted, distinct codes of the ledger accounts used by the posting lines
func postingLedgerAccountCodes(lines []ledgerPostingLine, assetCode domain.AssetCode) []string {
	seen := make(map[string]bool)
	codes := make([]string, 0, len(lines)*2)
	for _, line := range lines {
		for _, side := range []ledgerPostingSide{line.debit, line.credit} {
			code := ledgerAccountCode(side.base, assetCode)
			if !seen[code] {
				seen[code] = true
				codes = append(codes, code)
			}
		}
	}
	sort.Strings(codes)
	return codes
}

// buildLedgerEntries turns the posting lines into entries (debit then credit of each line, sequenced from 1), each one
// with its ledger account taken from accountsByCode. A missing or invalid account is a ledger configuration failure.
func buildLedgerEntries(
	ledgerTransactionID string,
	asset *domain.Asset,
	amount int64,
	lines []ledgerPostingLine,
	accountsByCode map[string]*domain.LedgerAccount,
) ([]*domain.LedgerEntry, error) {
	entries := make([]*domain.LedgerEntry, 0, len(lines)*2)
	for _, line := range lines {
		sides := []struct {
			side      ledgerPostingSide
			direction domain.LedgerBalanceDirection
		}{
			{line.debit, domain.LEDGER_ACCOUNT_DEBIT},
			{line.credit, domain.LEDGER_ACCOUNT_CREDIT},
		}
		for _, item := range sides {
			code := ledgerAccountCode(item.side.base, asset.Code)
			account := accountsByCode[code]
			if account == nil {
				return nil, fmt.Errorf("%w: ledger account %s not found", ErrLedgerNotConfigured, code)
			}
			if err := validateLedgerAccount(account); err != nil {
				return nil, fmt.Errorf("%w: ledger account %s: %w", ErrLedgerNotConfigured, code, err)
			}

			var walletID *string
			if item.side.wallet != nil {
				id := item.side.wallet.ID
				walletID = &id
			}
			entries = append(entries, &domain.LedgerEntry{
				ID:                  uuid.NewString(),
				LedgerTransactionID: ledgerTransactionID,
				LedgerAccountID:     account.ID,
				LedgerAccount:       account,
				AssetID:             asset.ID,
				WalletID:            walletID,
				Amount:              amount,
				Direction:           item.direction,
				Sequence:            int64(len(entries) + 1),
			})
		}
	}

	return entries, nil
}

// buildReversalEntries returns the entries of a ledger transaction with the directions inverted (same accounts, amounts and
// wallets) and sequenced in the reverse order; the original entries are not changed
func buildReversalEntries(ledgerTransactionID string, original []*domain.LedgerEntry) []*domain.LedgerEntry {
	ordered := make([]*domain.LedgerEntry, len(original))
	copy(ordered, original)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Sequence > ordered[j].Sequence })

	entries := make([]*domain.LedgerEntry, 0, len(ordered))
	for _, entry := range ordered {
		direction := domain.LEDGER_ACCOUNT_DEBIT
		if entry.Direction == domain.LEDGER_ACCOUNT_DEBIT {
			direction = domain.LEDGER_ACCOUNT_CREDIT
		}

		var walletID *string
		if entry.WalletID != nil {
			id := *entry.WalletID
			walletID = &id
		}
		entries = append(entries, &domain.LedgerEntry{
			ID:                  uuid.NewString(),
			LedgerTransactionID: ledgerTransactionID,
			LedgerAccountID:     entry.LedgerAccountID,
			LedgerAccount:       entry.LedgerAccount,
			AssetID:             entry.AssetID,
			WalletID:            walletID,
			Amount:              entry.Amount,
			Direction:           direction,
			Sequence:            int64(len(entries) + 1),
		})
	}

	return entries
}
