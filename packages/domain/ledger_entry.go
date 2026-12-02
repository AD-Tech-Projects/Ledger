package domain

type LedgerEntry struct {
	ID string

	LedgerTransactionID string
	LedgerTransaction   *LedgerTransaction

	LedgerAccountID string
	LedgerAccount   *LedgerAccount

	AssetID string // AssetID must match the asset of the ledger account.
	Asset   *Asset

	// NOTE - the wallet affected by the entry; only the entries of the users' balance accounts (2001, 2002 and 2003) carry it
	WalletID *string
	Wallet   *Wallet

	Amount    int64                  // Amount is always positive and expressed in the smallest unit of the asset.
	Direction LedgerBalanceDirection // Direction is the side of the entry: DEBIT or CREDIT.
	Sequence  int64                  // The sequence number of the entry within the transaction, starting from 1
}
