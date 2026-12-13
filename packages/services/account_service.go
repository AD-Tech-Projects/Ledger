package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/models"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/repositories"
	"github.com/AD-Tech-Projects/Ledger/packages/services/helpers"
)

type AccountService struct {
	accountRepository *repositories.GormRepository[models.AccountModel, domain.Account]
	ownerService      *OwnerService
}

func NewAccountService(
	accountRepository *repositories.GormRepository[models.AccountModel, domain.Account],
	ownerService *OwnerService,
) *AccountService {
	return &AccountService{
		accountRepository: accountRepository,
		ownerService:      ownerService,
	}
}

var ErrAccountNotFound = errors.New("external account not found")

// Create registers an external account of an existing owner. The received account is not changed and the payment
// identifiers of the account are not registered.
func (s *AccountService) Create(ctx context.Context, account *domain.Account) (*domain.Account, error) {
	if account == nil {
		return nil, &accountValidationError{message: "external account is required"}
	}

	created := normalizeAccount(account)
	if err := validateAccount(created); err != nil {
		return nil, err
	}

	owner, err := s.ownerService.GetById(ctx, created.OwnerID)
	if err != nil {
		return nil, err
	}
	created.OwnerID = owner.ID
	created.Owner = owner

	created.ID = uuid.NewString()
	if err := s.accountRepository.Create(ctx, created); err != nil {
		return nil, fmt.Errorf("failed to create external account: %w", err)
	}

	return created, nil
}

func (s *AccountService) GetById(ctx context.Context, id string) (*domain.Account, error) {
	canonicalID, err := helpers.CanonicalUUID(id)
	if err != nil {
		return nil, &accountValidationError{message: "external account id must be a valid UUID"}
	}

	account, err := s.accountRepository.GetByID(ctx, canonicalID)
	if err != nil {
		return nil, fmt.Errorf("failed to get external account by id: %w", err)
	}
	if account == nil {
		return nil, fmt.Errorf("%w: %s", ErrAccountNotFound, canonicalID)
	}

	return account, nil
}
