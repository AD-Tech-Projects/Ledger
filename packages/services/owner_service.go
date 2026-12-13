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

type OwnerService struct {
	ownerRepository *repositories.GormRepository[models.OwnerModel, domain.Owner]
}

func NewOwnerService(
	ownerRepository *repositories.GormRepository[models.OwnerModel, domain.Owner],
) *OwnerService {
	return &OwnerService{
		ownerRepository: ownerRepository,
	}
}

var (
	ErrOwnerNotFound = errors.New("owner not found")
	ErrInvalidOwner  = errors.New("invalid owner")

	ErrOwnerAlreadyExists = errors.New("owner already exists")
)

func (s *OwnerService) GetById(ctx context.Context, id string) (*domain.Owner, error) {
	canonicalID, err := helpers.CanonicalUUID(id)
	if err != nil {
		return nil, &ownerValidationError{message: "owner id must be a valid UUID"}
	}

	owner, err := s.ownerRepository.GetByID(ctx, canonicalID)
	if err != nil {
		return nil, fmt.Errorf("failed to get owner by id: %w", err)
	}
	if owner == nil {
		return nil, fmt.Errorf("%w: owner %s", ErrOwnerNotFound, canonicalID)
	}

	return owner, nil
}

// FindOrCreate returns the owner with the same unique identifier, creating it when it does not exist. The received owner
// is not changed.
func (s *OwnerService) FindOrCreate(ctx context.Context, owner *domain.Owner) (*domain.Owner, error) {
	return s.findOrCreate(ctx, s.ownerRepository, owner)
}

// FindOrCreateWithDB is FindOrCreate inside the database transaction tx of the caller. The insert ignores a conflict with a
// concurrent insert of the same owner (ON CONFLICT DO NOTHING), which would otherwise abort the whole transaction in
// PostgreSQL, and then reads the owner that won.
func (s *OwnerService) FindOrCreateWithDB(ctx context.Context, tx *gorm.DB, owner *domain.Owner) (*domain.Owner, error) {
	return s.findOrCreate(ctx, s.ownerRepository.WithDB(tx), owner)
}

func (s *OwnerService) findOrCreate(
	ctx context.Context,
	ownerRepo *repositories.GormRepository[models.OwnerModel, domain.Owner],
	owner *domain.Owner,
) (*domain.Owner, error) {
	if owner == nil {
		return nil, &ownerValidationError{message: "owner is required"}
	}

	found, err := s.findByUniqueIdentifier(ctx, ownerRepo, owner.CountryCode, owner.Type, owner.UniqueIdentifier)
	if !errors.Is(err, ErrOwnerNotFound) {
		return found, err
	}

	prepared, err := prepareOwner(owner)
	if err != nil {
		return nil, err
	}
	if prepared.ID == "" {
		prepared.ID = uuid.NewString()
	}

	isCreated, err := ownerRepo.CreateIfAbsent(ctx, prepared)
	if err != nil {
		return nil, fmt.Errorf("failed to create owner: %w", err)
	}
	if isCreated {
		return prepared, nil
	}

	return s.findByUniqueIdentifier(ctx, ownerRepo, prepared.CountryCode, prepared.Type, prepared.UniqueIdentifier)
}

func (s *OwnerService) FindByUniqueIdentifier(
	ctx context.Context,
	countryCode domain.CountryCode,
	ownerType domain.OwnerType,
	document string,
) (*domain.Owner, error) {
	return s.findByUniqueIdentifier(ctx, s.ownerRepository, countryCode, ownerType, document)
}

func (s *OwnerService) findByUniqueIdentifier(
	ctx context.Context,
	ownerRepo *repositories.GormRepository[models.OwnerModel, domain.Owner],
	countryCode domain.CountryCode,
	ownerType domain.OwnerType,
	document string,
) (*domain.Owner, error) {
	uniqueIdentifier, err := resolveOwnerUniqueIdentifier(countryCode, ownerType, document)
	if err != nil {
		return nil, err
	}

	foundOwner, err := ownerRepo.FindOne(ctx, &domain.Owner{UniqueIdentifier: uniqueIdentifier})
	if err != nil {
		return nil, fmt.Errorf("failed to find owner by unique identifier: %w", err)
	}
	if foundOwner == nil {
		return nil, fmt.Errorf("%w: no owner with the informed unique identifier", ErrOwnerNotFound)
	}

	return foundOwner, nil
}

// Create registers an owner. The received owner is not changed: the created one (with the built unique identifier and the
// generated ID) is returned.
func (s *OwnerService) Create(ctx context.Context, owner *domain.Owner) (*domain.Owner, error) {
	if owner == nil {
		return nil, &ownerValidationError{message: "owner is required"}
	}

	created, err := prepareOwner(owner)
	if err != nil {
		return nil, err
	}

	existingOwner, err := s.ownerRepository.FindOne(ctx, &domain.Owner{UniqueIdentifier: created.UniqueIdentifier})
	if err != nil {
		return nil, fmt.Errorf("failed to check existing owner: %w", err)
	}
	if existingOwner != nil {
		return nil, fmt.Errorf("%w: an owner with the informed unique identifier is already registered", ErrOwnerAlreadyExists)
	}

	if created.ID == "" {
		created.ID = uuid.NewString()
	}

	if err := s.ownerRepository.Create(ctx, created); err != nil {
		if errors.Is(err, repositories.ErrDuplicatedKey) {
			return nil, fmt.Errorf("%w: an owner with the informed unique identifier is already registered", ErrOwnerAlreadyExists)
		}
		return nil, fmt.Errorf("failed to create owner: %w", err)
	}

	return created, nil
}

// prepareOwner returns a copy of the owner with the unique identifier built and validated
func prepareOwner(owner *domain.Owner) (*domain.Owner, error) {
	prepared := *owner
	uniqueIdentifier, err := resolveOwnerUniqueIdentifier(prepared.CountryCode, prepared.Type, prepared.UniqueIdentifier)
	if err != nil {
		return nil, err
	}
	prepared.UniqueIdentifier = uniqueIdentifier
	if err := validateOwner(&prepared); err != nil {
		return nil, err
	}
	return &prepared, nil
}
