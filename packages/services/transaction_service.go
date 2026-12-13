package services

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/models"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/repositories"
	"github.com/AD-Tech-Projects/Ledger/packages/services/helpers"
)

type TransactionService struct {
	transactionRepository *repositories.GormRepository[models.TransactionModel, domain.Transaction]
	walletRepository      *repositories.GormRepository[models.WalletModel, domain.Wallet]
	ledgerService         *LedgerService
}

func NewTransactionService(
	transactionRepository *repositories.GormRepository[models.TransactionModel, domain.Transaction],
	walletRepository *repositories.GormRepository[models.WalletModel, domain.Wallet],
	ledgerService *LedgerService,
) *TransactionService {
	return &TransactionService{
		transactionRepository: transactionRepository,
		walletRepository:      walletRepository,
		ledgerService:         ledgerService,
	}
}

var (
	ErrInvalidTransaction  = errors.New("invalid transaction")
	ErrTransactionNotFound = errors.New("transaction not found")
)

func (s *TransactionService) Create(ctx context.Context, input CreateTransactionInput) (*domain.Transaction, error) {
	if err := validateCreateTransactionInput(&input); err != nil {
		return nil, err
	}

	transaction := &domain.Transaction{
		ID:               uuid.NewString(),
		Amount:           input.Amount,
		Type:             input.Type,
		Status:           domain.TRANSACTION_PENDING,
		Description:      input.Description,
		ReferenceID:      input.ReferenceID,
		ReversalOriginID: input.ReversalOriginID,
	}

	var transactionFailure error
	err := s.transactionRepository.Transaction(ctx, func(tx *gorm.DB) error {
		walletRepo := s.walletRepository.WithDB(tx)
		transactionRepo := s.transactionRepository.WithDB(tx)

		sourceWalletID, destinationWalletID := input.SourceWalletID, input.DestinationWalletID
		if transaction.Type == domain.TRANSACTION_REVERSAL {
			origin, err := lockReversalOrigin(ctx, transactionRepo, *input.ReversalOriginID)
			if err != nil {
				return err
			}
			transaction.ReversalOrigin = origin
			if transaction.Amount == 0 {
				transaction.Amount = origin.Amount
			}
			sourceWalletID, destinationWalletID = getReversalWalletIDs(origin)
		}

		wallets, err := lockWallets(ctx, walletRepo, sourceWalletID, destinationWalletID)
		if err != nil {
			return err
		}
		transaction.SourceWallet = walletByID(wallets, sourceWalletID)
		transaction.DestinationWallet = walletByID(wallets, destinationWalletID)
		// NOTE - an informed wallet that was not resolved must never be treated as not informed (that would change the effect)
		isSourceUnresolved := sourceWalletID != nil && transaction.SourceWallet == nil
		isDestinationUnresolved := destinationWalletID != nil && transaction.DestinationWallet == nil
		if isSourceUnresolved || isDestinationUnresolved {
			return errors.New("an informed wallet was not resolved after being locked")
		}
		transaction.SourceWalletID = sourceWalletID
		transaction.DestinationWalletID = destinationWalletID
		transaction.AssetID = transactionAssetID(transaction)
		if transaction.AssetID != "" {
			asset, err := s.ledgerService.findAsset(ctx, tx, transaction.AssetID)
			if err != nil {
				return err
			}
			transaction.Asset = asset
		}

		// NOTE - a rejected transaction is recorded as FAILED in this same database transaction, which already holds the
		// wallet locks, and the wallets are not updated, so their balances stay unchanged
		transactionFailure = validateTransaction(transaction)
		if transactionFailure == nil {
			transactionFailure = applyTransaction(transaction)
		}
		var posting *ledgerPosting
		if transactionFailure == nil {
			var err error
			posting, err = s.ledgerService.prepare(ctx, tx, transaction)
			var postingFailure *ledgerPostingFailure
			switch {
			case errors.As(err, &postingFailure):
				transactionFailure = postingFailure.toTransactionError(transaction.Type)
			case err != nil:
				return err
			}
		}
		if transactionFailure != nil {
			transaction.Status = domain.TRANSACTION_FAILED
			if err := transactionRepo.Create(ctx, transaction); err != nil {
				// NOTE - the database error wins (HTTP 500, rollback); the business error is kept in the message for the logs only
				return fmt.Errorf("failed to persist failed transaction (rejected with: %v): %w", transactionFailure, err)
			}
			return nil
		}

		for _, wallet := range wallets {
			if err := walletRepo.Update(ctx, wallet); err != nil {
				return fmt.Errorf("failed to update wallet %s: %w", wallet.ID, err)
			}
		}

		transaction.Status = domain.TRANSACTION_COMPLETED
		now := time.Now()
		transaction.CompletedAt = &now
		if err := transactionRepo.Create(ctx, transaction); err != nil {
			return fmt.Errorf("failed to create transaction: %w", err)
		}

		return s.ledgerService.persist(ctx, tx, posting)
	})
	if err != nil {
		return nil, err
	}
	if transactionFailure != nil {
		return nil, transactionFailure
	}

	return transaction, nil
}

// lockReversalOrigin locks the original transaction row, so concurrent reversals of the same transaction are serialized,
// and rejects transactions that were already reversed.
func lockReversalOrigin(
	ctx context.Context,
	transactionRepo *repositories.GormRepository[models.TransactionModel, domain.Transaction],
	originID string,
) (*domain.Transaction, error) {
	origin, err := transactionRepo.GetByID(ctx, originID, repositories.ForUpdate[models.TransactionModel]())
	if err != nil {
		return nil, fmt.Errorf("failed to get reversal origin transaction: %w", err)
	}
	if origin == nil {
		return nil, fmt.Errorf("%w: reversal origin transaction %s not found", ErrInvalidTransaction, originID)
	}

	existingReversal, err := transactionRepo.FindOne(ctx, &domain.Transaction{
		Type:             domain.TRANSACTION_REVERSAL,
		Status:           domain.TRANSACTION_COMPLETED,
		ReversalOriginID: &originID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to check existing reversals: %w", err)
	}
	if existingReversal != nil {
		return nil, fmt.Errorf("%w: transaction %s was already reversed by %s", ErrInvalidTransaction, originID, existingReversal.ID)
	}

	return origin, nil
}

// lockWallets loads the wallets with SELECT ... FOR UPDATE, always in the same (sorted)
// order to avoid deadlocks between concurrent transactions that touch the same wallets.
func lockWallets(
	ctx context.Context,
	walletRepo *repositories.GormRepository[models.WalletModel, domain.Wallet],
	walletIDs ...*string,
) ([]*domain.Wallet, error) {
	ids := make([]string, 0, len(walletIDs))
	for _, id := range walletIDs {
		if id != nil {
			ids = append(ids, *id)
		}
	}
	sort.Strings(ids)

	wallets := make([]*domain.Wallet, 0, len(ids))
	for _, id := range ids {
		wallet, err := walletRepo.GetByID(ctx, id, repositories.ForUpdate[models.WalletModel]())
		if err != nil {
			return nil, fmt.Errorf("failed to get wallet %s: %w", id, err)
		}
		if wallet == nil {
			return nil, fmt.Errorf("%w: wallet %s", ErrWalletNotFound, id)
		}
		wallets = append(wallets, wallet)
	}

	return wallets, nil
}

func walletByID(wallets []*domain.Wallet, id *string) *domain.Wallet {
	if id == nil {
		return nil
	}
	for _, wallet := range wallets {
		if wallet.ID == *id {
			return wallet
		}
	}
	return nil
}

func transactionAssetID(transaction *domain.Transaction) string {
	for _, wallet := range []*domain.Wallet{transaction.SourceWallet, transaction.DestinationWallet} {
		if wallet != nil {
			return wallet.AssetID
		}
	}
	return ""
}

func (s *TransactionService) GetById(ctx context.Context, id string) (*domain.Transaction, error) {
	canonicalID, err := helpers.CanonicalUUID(id)
	if err != nil {
		return nil, &transactionValidationError{message: "transaction id must be a valid UUID"}
	}

	transaction, err := s.transactionRepository.GetByID(ctx, canonicalID,
		repositories.Join(models.TransactionAssociations.Asset),
		repositories.Join(models.TransactionAssociations.SourceWallet),
		repositories.Join(repositories.Nested(models.TransactionAssociations.SourceWallet, models.WalletAssociations.Owner)),
		repositories.Join(models.TransactionAssociations.DestinationWallet),
		repositories.Join(repositories.Nested(models.TransactionAssociations.DestinationWallet, models.WalletAssociations.Owner)),
		repositories.Join(models.TransactionAssociations.ReversalOrigin))
	if err != nil {
		return nil, fmt.Errorf("failed to get transaction by id: %w", err)
	}
	if transaction == nil {
		return nil, ErrTransactionNotFound
	}

	return transaction, nil
}

// GetAll lists the transactions matching the filter by example; the identifiers of the filter must be valid UUIDs and its
// text fields must be clean. The received filter is not changed.
func (s *TransactionService) GetAll(ctx context.Context, filter *domain.Transaction) ([]*domain.Transaction, error) {
	var canonicalFilter *domain.Transaction
	if filter != nil {
		copied := *filter
		canonicalFilter = &copied

		isCleanFilter := helpers.IsCleanText(string(filter.Status)) && helpers.IsCleanText(string(filter.Type))
		if !isCleanFilter {
			return nil, &transactionValidationError{message: "filters must not have control characters or invalid UTF-8"}
		}
		if canonicalFilter.ID != "" {
			canonicalID, err := helpers.CanonicalUUID(canonicalFilter.ID)
			if err != nil {
				return nil, &transactionValidationError{message: "filter ids must be valid UUIDs"}
			}
			canonicalFilter.ID = canonicalID
		}
		for _, wallet := range []**domain.Wallet{&canonicalFilter.SourceWallet, &canonicalFilter.DestinationWallet} {
			if *wallet == nil {
				continue
			}
			canonicalWalletID, err := helpers.CanonicalUUID((*wallet).ID)
			if err != nil {
				return nil, &transactionValidationError{message: "filter ids must be valid UUIDs"}
			}
			*wallet = &domain.Wallet{ID: canonicalWalletID}
		}
	}

	transactions, err := s.transactionRepository.FindAll(ctx, canonicalFilter)
	if err != nil {
		return nil, fmt.Errorf("failed to get transactions: %w", err)
	}

	return transactions, nil
}
