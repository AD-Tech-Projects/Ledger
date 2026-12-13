package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/models"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/repositories"
)

type AssetService struct {
	assetRepository         *repositories.GormRepository[models.AssetModel, domain.Asset]
	ledgerAccountRepository *repositories.GormRepository[models.LedgerAccountModel, domain.LedgerAccount]
}

func NewAssetService(
	assetRepository *repositories.GormRepository[models.AssetModel, domain.Asset],
	ledgerAccountRepository *repositories.GormRepository[models.LedgerAccountModel, domain.LedgerAccount],
) *AssetService {
	return &AssetService{
		assetRepository:         assetRepository,
		ledgerAccountRepository: ledgerAccountRepository,
	}
}

var (
	ErrAssetNotFound      = errors.New("asset not found")
	ErrAssetAlreadyExists = errors.New("asset already exists")
)

func (s *AssetService) FindByCode(ctx context.Context, code string) (*domain.Asset, error) {
	normalizedCode := strings.ToUpper(strings.TrimSpace(code))
	if normalizedCode == "" {
		return nil, &assetValidationError{message: "asset code is required"}
	}

	if !isValidAssetCode(domain.AssetCode(normalizedCode)) {
		return nil, &assetValidationError{message: "asset code must have only letters and digits, up to 10 characters"}
	}

	foundAsset, err := s.assetRepository.FindOne(ctx, &domain.Asset{Code: domain.AssetCode(normalizedCode)})
	if err != nil {
		return nil, fmt.Errorf("failed to find asset by code: %w", err)
	}
	if foundAsset == nil {
		return nil, fmt.Errorf("%w: asset with code %s", ErrAssetNotFound, normalizedCode)
	}

	return foundAsset, nil
}

// Create registers the asset and, in the same database transaction, its ledger accounts of the chart of accounts, so
// transactions can be posted for it. The received asset is not changed.
func (s *AssetService) Create(ctx context.Context, asset *domain.Asset) (*domain.Asset, error) {
	if asset == nil {
		return nil, &assetValidationError{message: "asset is required"}
	}

	created := normalizeAsset(asset)
	if err := validateAsset(created); err != nil {
		return nil, err
	}

	existingAsset, err := s.assetRepository.FindOne(ctx, &domain.Asset{Code: created.Code})
	if err != nil {
		return nil, fmt.Errorf("failed to check existing asset: %w", err)
	}
	if existingAsset != nil {
		return nil, fmt.Errorf("%w: asset with code %s", ErrAssetAlreadyExists, created.Code)
	}

	created.ID = uuid.NewString()
	ledgerAccounts, err := buildAssetLedgerAccounts(created)
	if err != nil {
		return nil, err
	}

	err = s.assetRepository.Transaction(ctx, func(tx *gorm.DB) error {
		assetRepo := s.assetRepository.WithDB(tx)
		ledgerAccountRepo := s.ledgerAccountRepository.WithDB(tx)

		if err := assetRepo.Create(ctx, created); err != nil {
			if errors.Is(err, repositories.ErrDuplicatedKey) {
				return fmt.Errorf("%w: asset with code %s", ErrAssetAlreadyExists, created.Code)
			}
			return fmt.Errorf("failed to create asset: %w", err)
		}

		for _, ledgerAccount := range ledgerAccounts {
			if err := ledgerAccountRepo.Create(ctx, ledgerAccount); err != nil {
				return fmt.Errorf("failed to create ledger account %s: %w", ledgerAccount.Code, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}
