package handlers

type Handlers struct {
	Owner       *OwnerHandler
	Asset       *AssetHandler
	AssetPrice  *AssetPriceHandler
	Account     *AccountHandler
	Wallet      *WalletHandler
	Transaction *TransactionHandler
}
