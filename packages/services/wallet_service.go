package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/models"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/repositories"
	"github.com/AD-Tech-Projects/Ledger/packages/services/helpers"
)

type WalletService struct {
	walletRepository *repositories.GormRepository[models.WalletModel, domain.Wallet]
	ownerService     *OwnerService
	assetService     *AssetService
	accountService   *AccountService
}

func NewWalletService(
	walletRepository *repositories.GormRepository[models.WalletModel, domain.Wallet],
	ownerService *OwnerService,
	assetService *AssetService,
	accountService *AccountService,
) *WalletService {
	return &WalletService{
		walletRepository: walletRepository,
		ownerService:     ownerService,
		assetService:     assetService,
		accountService:   accountService,
	}
}

var (
	ErrInvalidWallet       = errors.New("invalid wallet")
	ErrWalletNotFound      = errors.New("wallet not found")
	ErrWalletAlreadyExists = errors.New("active wallet already exists")
)

// Create opens a wallet with zero balances. Everything is validated before anything is written, and a new owner is created in
// the same database transaction as its wallet, so a failure never leaves a stray owner behind.
func (s *WalletService) Create(ctx context.Context, input CreateWalletInput) (*domain.Wallet, error) {
	if err := validateCreateWalletInput(&input); err != nil {
		return nil, err
	}

	asset, err := s.assetService.FindByCode(ctx, input.AssetCode)
	if err != nil {
		return nil, err
	}
	if err := validateActiveAsset(asset); err != nil {
		return nil, err
	}

	var account *domain.Account
	if input.AccountID != nil {
		if account, err = s.accountService.GetById(ctx, *input.AccountID); err != nil {
			return nil, err
		}
	}

	owner, ownerToCreate, err := s.resolveOwner(ctx, input, account != nil)
	if err != nil {
		return nil, err
	}

	wallet := &domain.Wallet{
		ID:      uuid.NewString(),
		Status:  input.Status,
		Type:    input.Type,
		AssetID: asset.ID,
	}
	if account != nil {
		wallet.AccountID = &account.ID
	}
	if owner != nil {
		wallet.OwnerID = owner.ID
	} else {
		wallet.OwnerID = ownerToCreate.ID
	}
	if err := validateWallet(wallet); err != nil {
		return nil, err
	}
	if err := validateWalletAccount(wallet, account); err != nil {
		return nil, err
	}

	err = s.walletRepository.Transaction(ctx, func(tx *gorm.DB) error {
		walletRepo := s.walletRepository.WithDB(tx)

		if owner == nil {
			createdOwner, err := s.ownerService.FindOrCreateWithDB(ctx, tx, ownerToCreate)
			if err != nil {
				return err
			}
			wallet.OwnerID = createdOwner.ID
		}
		existing, err := walletRepo.FindOne(ctx, &domain.Wallet{
			AssetID: wallet.AssetID,
			OwnerID: wallet.OwnerID,
			Type:    wallet.Type,
			Status:  domain.WALLET_ACTIVE,
		})
		if err != nil {
			return fmt.Errorf("failed to check existing active wallet: %w", err)
		}
		if existing != nil {
			return ErrWalletAlreadyExists
		}
		if err := walletRepo.Create(ctx, wallet); err != nil {
			if errors.Is(err, repositories.ErrDuplicatedKey) {
				return ErrWalletAlreadyExists
			}
			return fmt.Errorf("failed to create wallet: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return s.GetById(ctx, wallet.ID)
}

// resolveOwner returns the existing owner of the request or, when there is none yet, the validated owner to be created
// (with its ID already generated, so the wallet can be validated before the owner is persisted)
func (s *WalletService) resolveOwner(ctx context.Context, input CreateWalletInput, hasAccount bool) (*domain.Owner, *domain.Owner, error) {
	if input.OwnerID != "" {
		owner, err := s.ownerService.GetById(ctx, input.OwnerID)
		return owner, nil, err
	}

	identity := input.Owner
	owner, err := s.ownerService.FindByUniqueIdentifier(ctx, identity.CountryCode, identity.Type, identity.UniqueIdentifier)
	if err == nil {
		return owner, nil, nil
	}
	if !errors.Is(err, ErrOwnerNotFound) {
		return nil, nil, err
	}
	if hasAccount {
		return nil, nil, &walletValidationError{message: "external account cannot belong to an owner that does not exist"}
	}

	ownerToCreate, err := prepareOwner(identity)
	if err != nil {
		return nil, nil, err
	}
	ownerToCreate.ID = uuid.NewString()
	return nil, ownerToCreate, nil
}

func (s *WalletService) GetById(ctx context.Context, id string) (*domain.Wallet, error) {
	canonicalID, err := helpers.CanonicalUUID(id)
	if err != nil {
		return nil, &walletValidationError{message: "wallet id must be a valid UUID"}
	}

	wallet, err := s.walletRepository.GetByID(ctx, canonicalID,
		repositories.Join(models.WalletAssociations.Asset),
		repositories.Join(models.WalletAssociations.Owner),
		repositories.Join(models.WalletAssociations.Account),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get wallet by id: %w", err)
	}
	if wallet == nil {
		return nil, ErrWalletNotFound
	}

	return wallet, nil
}

// GetAll lists the wallets matching the filter by example; the identifiers of the filter must be valid UUIDs and its text
// fields must be clean. The received filter is not changed.
func (s *WalletService) GetAll(ctx context.Context, filter *domain.Wallet) ([]*domain.Wallet, error) {
	var canonicalFilter *domain.Wallet
	if filter != nil {
		copied := *filter
		canonicalFilter = &copied
		for _, id := range []*string{&canonicalFilter.ID, &canonicalFilter.AssetID, &canonicalFilter.OwnerID} {
			if *id == "" {
				continue
			}
			canonical, err := helpers.CanonicalUUID(*id)
			if err != nil {
				return nil, &walletValidationError{message: "filter ids must be valid UUIDs"}
			}
			*id = canonical
		}
		isCleanFilter := helpers.IsCleanText(string(filter.Status)) && helpers.IsCleanText(string(filter.Type))
		if !isCleanFilter {
			return nil, &walletValidationError{message: "filters must not have control characters or invalid UTF-8"}
		}
	}

	wallets, err := s.walletRepository.FindAll(ctx, canonicalFilter)
	if err != nil {
		return nil, fmt.Errorf("failed to get wallets: %w", err)
	}

	return wallets, nil
}

// Deactivate marks the wallet as INACTIVE. The wallet row is locked (SELECT ... FOR UPDATE) in a database transaction
// before it is saved, so a concurrent balance change cannot be overwritten.
func (s *WalletService) Deactivate(ctx context.Context, id string) error {
	canonicalID, err := helpers.CanonicalUUID(id)
	if err != nil {
		return &walletValidationError{message: "wallet id must be a valid UUID"}
	}

	return s.walletRepository.Transaction(ctx, func(tx *gorm.DB) error {
		walletRepo := s.walletRepository.WithDB(tx)

		wallet, err := walletRepo.GetByID(ctx, canonicalID, repositories.ForUpdate[models.WalletModel]())
		if err != nil {
			return fmt.Errorf("failed to get wallet by id: %w", err)
		}
		if wallet == nil {
			return ErrWalletNotFound
		}

		wallet.Status = domain.WALLET_INACTIVE
		if err := walletRepo.Update(ctx, wallet); err != nil {
			return fmt.Errorf("failed to deactivate wallet: %w", err)
		}
		return nil
	})
}

// Activate marks an INACTIVE wallet as ACTIVE. The row is locked and the service checks the
// (asset, owner, type) uniqueness rule before it is saved.
func (s *WalletService) Activate(ctx context.Context, id string) error {
	canonicalID, err := helpers.CanonicalUUID(id)
	if err != nil {
		return &walletValidationError{message: "wallet id must be a valid UUID"}
	}

	return s.walletRepository.Transaction(ctx, func(tx *gorm.DB) error {
		walletRepo := s.walletRepository.WithDB(tx)

		wallet, err := walletRepo.GetByID(ctx, canonicalID, repositories.ForUpdate[models.WalletModel]())
		if err != nil {
			return fmt.Errorf("failed to get wallet by id: %w", err)
		}
		if wallet == nil {
			return ErrWalletNotFound
		}
		if wallet.Status == domain.WALLET_ACTIVE {
			return nil
		}

		existing, err := walletRepo.FindOne(ctx, &domain.Wallet{
			AssetID: wallet.AssetID,
			OwnerID: wallet.OwnerID,
			Type:    wallet.Type,
			Status:  domain.WALLET_ACTIVE,
		})
		if err != nil {
			return fmt.Errorf("failed to check existing active wallet: %w", err)
		}
		if existing != nil {
			return ErrWalletAlreadyExists
		}

		wallet.Status = domain.WALLET_ACTIVE
		if err := walletRepo.Update(ctx, wallet); err != nil {
			if errors.Is(err, repositories.ErrDuplicatedKey) {
				return ErrWalletAlreadyExists
			}
			return fmt.Errorf("failed to activate wallet: %w", err)
		}
		return nil
	})
}
