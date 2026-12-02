package container

import hdlrs "github.com/AD-Tech-Projects/Ledger/packages/handlers"

func newHandlers(svc *Services) *hdlrs.Handlers {
	return &hdlrs.Handlers{
		Owner:       hdlrs.NewOwnerHandler(svc.Owner),
		Asset:       hdlrs.NewAssetHandler(svc.Asset),
		AssetPrice:  hdlrs.NewAssetPriceHandler(svc.AssetPrice),
		Account:     hdlrs.NewAccountHandler(svc.Account),
		Wallet:      hdlrs.NewWalletHandler(svc.Wallet),
		Transaction: hdlrs.NewTransactionHandler(svc.Transaction),
	}
}
