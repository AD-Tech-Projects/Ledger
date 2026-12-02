package container

import "github.com/AD-Tech-Projects/Ledger/packages/services"

// Services shared by all the entry points
type Services struct {
	Owner       *services.OwnerService
	Asset       *services.AssetService
	AssetPrice  *services.AssetPriceService
	Account     *services.AccountService
	Wallet      *services.WalletService
	Ledger      *services.LedgerService
	Transaction *services.TransactionService
}

func newServices(repos *repositorySet) *Services {
	ownerService := services.NewOwnerService(repos.owner)
	assetService := services.NewAssetService(repos.asset, repos.ledgerAccount)
	assetPriceService := services.NewAssetPriceService(repos.assetPrice, assetService)
	accountService := services.NewAccountService(repos.account, ownerService)
	walletService := services.NewWalletService(repos.wallet, ownerService, assetService, accountService)
	ledgerService := services.NewLedgerService(repos.asset, repos.ledgerAccount, repos.ledgerTransaction, repos.ledgerEntry)
	transactionService := services.NewTransactionService(repos.transaction, repos.wallet, ledgerService)

	return &Services{
		Owner:       ownerService,
		Asset:       assetService,
		AssetPrice:  assetPriceService,
		Account:     accountService,
		Wallet:      walletService,
		Ledger:      ledgerService,
		Transaction: transactionService,
	}
}
