package models

import (
	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/repositories"
)

type WalletModel struct {
	BaseModel
	Type            string        `gorm:"not null;uniqueIndex:idx_wallet_active_owner_asset_type,priority:1;where:status = 'ACTIVE' AND deleted_at IS NULL"`
	Status          string        `gorm:"not null"`
	Version         int64         `gorm:"not null"`
	FreeBalance     int64         `gorm:"not null;check:free_balance >= 0"`
	ReservedBalance int64         `gorm:"not null;check:reserved_balance >= 0"`
	HoldBalance     int64         `gorm:"not null;check:hold_balance >= 0"`
	OwnerID         string        `gorm:"type:uuid;not null;index;uniqueIndex:idx_wallet_active_owner_asset_type,priority:2;where:status = 'ACTIVE' AND deleted_at IS NULL"`
	Owner           *OwnerModel   `gorm:"foreignKey:OwnerID;references:ID"`
	AssetID         string        `gorm:"type:uuid;not null;index;uniqueIndex:idx_wallet_active_owner_asset_type,priority:3;where:status = 'ACTIVE' AND deleted_at IS NULL"`
	Asset           *AssetModel   `gorm:"foreignKey:AssetID;references:ID"`
	AccountID       *string       `gorm:"type:uuid;index"`
	Account         *AccountModel `gorm:"foreignKey:AccountID;references:ID"`
}

func (WalletModel) TableName() string {
	return "wallets"
}

var WalletAssociations = struct {
	Owner   repositories.Association[WalletModel, OwnerModel]
	Asset   repositories.Association[WalletModel, AssetModel]
	Account repositories.Association[WalletModel, AccountModel]
}{
	Owner:   repositories.MustAssociation[WalletModel, OwnerModel]("Owner"),
	Asset:   repositories.MustAssociation[WalletModel, AssetModel]("Asset"),
	Account: repositories.MustAssociation[WalletModel, AccountModel]("Account"),
}

func WalletToDomain(m *WalletModel) *domain.Wallet {
	if m == nil {
		return nil
	}
	accountID := m.AccountID
	account := AccountToDomain(m.Account)
	if account != nil {
		accountID = &account.ID
	}
	return &domain.Wallet{ID: m.ID, Type: domain.WalletType(m.Type), Status: domain.WalletStatus(m.Status),
		Version: m.Version, FreeBalance: m.FreeBalance, ReservedBalance: m.ReservedBalance,
		HoldBalance: m.HoldBalance, OwnerID: m.OwnerID, Owner: OwnerToDomain(m.Owner),
		AssetID: m.AssetID, Asset: AssetToDomain(m.Asset), AccountID: accountID, Account: account}
}

func WalletFromDomain(d *domain.Wallet) *WalletModel {
	if d == nil {
		return nil
	}
	model := &WalletModel{
		ID: d.ID, Type: string(d.Type), Status: string(d.Status),
		Version: d.Version, FreeBalance: d.FreeBalance, ReservedBalance: d.ReservedBalance,
		HoldBalance: d.HoldBalance, OwnerID: d.OwnerID, AssetID: d.AssetID, AccountID: d.AccountID,
	}
	return model
}
