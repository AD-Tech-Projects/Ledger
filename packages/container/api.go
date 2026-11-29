package container

import "github.com/AD-Tech-Projects/Ledger/packages/handlers"

func newHandlers(svc *Services) *handlers.Handlers {
	return &handlers.Handlers{
		Owner:       handlers.NewOwnerHandler(svc.Owner),
		Asset:       handlers.NewAssetHandler(svc.Asset),
		AssetPrice:  handlers.NewAssetPriceHandler(svc.AssetPrice),
		Account:     handlers.NewAccountHandler(svc.Account),
		Wallet:      handlers.NewWalletHandler(svc.Wallet),
		Transaction: handlers.NewTransactionHandler(svc.Transaction),
	}
}
