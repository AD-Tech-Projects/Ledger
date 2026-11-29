package container

import (
	"gorm.io/gorm"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/models"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/repositories"
)

type repositorySet struct {
	owner             *repositories.GormRepository[models.OwnerModel, domain.Owner]
	asset             *repositories.GormRepository[models.AssetModel, domain.Asset]
	assetPrice        *repositories.GormRepository[models.AssetPriceModel, domain.AssetPrice]
	account           *repositories.GormRepository[models.AccountModel, domain.Account]
	wallet            *repositories.GormRepository[models.WalletModel, domain.Wallet]
	transaction       *repositories.GormRepository[models.TransactionModel, domain.Transaction]
	ledgerAccount     *repositories.GormRepository[models.LedgerAccountModel, domain.LedgerAccount]
	ledgerTransaction *repositories.GormRepository[models.LedgerTransactionModel, domain.LedgerTransaction]
	ledgerEntry       *repositories.GormRepository[models.LedgerEntryModel, domain.LedgerEntry]
}

func newRepositories(db *gorm.DB) *repositorySet {
	return &repositorySet{
		owner:             repositories.NewRepository(db, models.OwnerToDomain, models.OwnerFromDomain),
		asset:             repositories.NewRepository(db, models.AssetToDomain, models.AssetFromDomain),
		assetPrice:        repositories.NewRepository(db, models.AssetPriceToDomain, models.AssetPriceFromDomain),
		account:           repositories.NewRepository(db, models.AccountToDomain, models.AccountFromDomain),
		wallet:            repositories.NewRepository(db, models.WalletToDomain, models.WalletFromDomain),
		transaction:       repositories.NewRepository(db, models.TransactionToDomain, models.TransactionFromDomain),
		ledgerAccount:     repositories.NewRepository(db, models.LedgerAccountToDomain, models.LedgerAccountFromDomain),
		ledgerTransaction: repositories.NewRepository(db, models.LedgerTransactionToDomain, models.LedgerTransactionFromDomain),
		ledgerEntry:       repositories.NewRepository(db, models.LedgerEntryToDomain, models.LedgerEntryFromDomain),
	}
}
