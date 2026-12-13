package services

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/models"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/repositories"
)

type AssetPriceService struct {
	assetPriceRepository *repositories.GormRepository[models.AssetPriceModel, domain.AssetPrice]
	assetService         *AssetService
}

func NewAssetPriceService(
	assetPriceRepository *repositories.GormRepository[models.AssetPriceModel, domain.AssetPrice],
	assetService *AssetService,
) *AssetPriceService {
	return &AssetPriceService{
		assetPriceRepository: assetPriceRepository,
		assetService:         assetService,
	}
}

type CreateAssetPriceInput struct {
	AssetCode      string
	QuoteAssetCode string
	Price          int64      // value of one unit of the asset in the smallest unit of the quote asset
	RecordedAt     *time.Time // defaults to the current time when nil
}

func (s *AssetPriceService) Create(ctx context.Context, input CreateAssetPriceInput) (*domain.AssetPrice, error) {
	asset, err := s.assetService.FindByCode(ctx, input.AssetCode)
	if err != nil {
		return nil, err
	}
	quoteAsset, err := s.assetService.FindByCode(ctx, input.QuoteAssetCode)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	recordedAt := now
	if input.RecordedAt != nil {
		recordedAt = *input.RecordedAt
	}

	price := &domain.AssetPrice{
		ID:           uuid.NewString(),
		Price:        input.Price,
		RecordedAt:   recordedAt,
		AssetID:      asset.ID,
		Asset:        asset,
		QuoteAssetID: quoteAsset.ID,
		QuoteAsset:   quoteAsset,
	}
	if err := validateAssetPrice(price); err != nil {
		return nil, err
	}
	if err := validateAssetPriceRecordedAt(price, now); err != nil {
		return nil, err
	}

	if err := s.assetPriceRepository.Create(ctx, price); err != nil {
		return nil, fmt.Errorf("failed to create asset price: %w", err)
	}

	return price, nil
}
