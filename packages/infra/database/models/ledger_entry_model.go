package models

import (
	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/repositories"
)

type LedgerEntryModel struct {
	BaseModel
	LedgerTransactionID string                  `gorm:"type:uuid;not null;uniqueIndex:idx_ledger_entries_transaction_sequence,priority:1"`
	LedgerTransaction   *LedgerTransactionModel `gorm:"foreignKey:LedgerTransactionID;references:ID"`
	LedgerAccountID     string                  `gorm:"type:uuid;not null;index"`
	LedgerAccount       *LedgerAccountModel     `gorm:"foreignKey:LedgerAccountID;references:ID"`
	AssetID             string                  `gorm:"type:uuid;not null;index"`
	Asset               *AssetModel             `gorm:"foreignKey:AssetID;references:ID"`
	WalletID            *string                 `gorm:"type:uuid;index"`
	Wallet              *WalletModel            `gorm:"foreignKey:WalletID;references:ID"`
	Amount              int64                   `gorm:"not null;check:amount > 0"`
	Direction           string                  `gorm:"not null;check:direction IN ('DEBIT', 'CREDIT')"`
	Sequence            int64                   `gorm:"not null;uniqueIndex:idx_ledger_entries_transaction_sequence,priority:2"`
}

func (LedgerEntryModel) TableName() string {
	return "ledger_entries"
}

var LedgerEntryAssociations = struct {
	LedgerTransaction repositories.Association[LedgerEntryModel, LedgerTransactionModel]
	LedgerAccount     repositories.Association[LedgerEntryModel, LedgerAccountModel]
	Asset             repositories.Association[LedgerEntryModel, AssetModel]
	Wallet            repositories.Association[LedgerEntryModel, WalletModel]
}{
	LedgerTransaction: repositories.MustAssociation[LedgerEntryModel, LedgerTransactionModel]("LedgerTransaction"),
	LedgerAccount:     repositories.MustAssociation[LedgerEntryModel, LedgerAccountModel]("LedgerAccount"),
	Asset:             repositories.MustAssociation[LedgerEntryModel, AssetModel]("Asset"),
	Wallet:            repositories.MustAssociation[LedgerEntryModel, WalletModel]("Wallet"),
}

func LedgerEntryToDomain(m *LedgerEntryModel) *domain.LedgerEntry {
	if m == nil {
		return nil
	}
	return &domain.LedgerEntry{
		ID:                  m.ID,
		LedgerTransactionID: m.LedgerTransactionID,
		LedgerTransaction:   LedgerTransactionToDomain(m.LedgerTransaction),
		LedgerAccountID:     m.LedgerAccountID,
		LedgerAccount:       LedgerAccountToDomain(m.LedgerAccount),
		AssetID:             m.AssetID,
		Asset:               AssetToDomain(m.Asset),
		WalletID:            m.WalletID,
		Wallet:              WalletToDomain(m.Wallet),
		Amount:              m.Amount,
		Direction:           domain.LedgerBalanceDirection(m.Direction),
		Sequence:            m.Sequence,
	}
}

func LedgerEntryFromDomain(d *domain.LedgerEntry) *LedgerEntryModel {
	if d == nil {
		return nil
	}
	return &LedgerEntryModel{
		ID:                  d.ID,
		LedgerTransactionID: d.LedgerTransactionID,
		LedgerAccountID:     d.LedgerAccountID,
		AssetID:             d.AssetID,
		WalletID:            d.WalletID,
		Amount:              d.Amount,
		Direction:           string(d.Direction),
		Sequence:            d.Sequence,
	}
}
