package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/models"
	"github.com/AD-Tech-Projects/Ledger/packages/infra/database/repositories"
)

// LedgerService builds and persists the ledger transaction and the entries of each transaction (double-entry posting).
// Its methods receive the database transaction of the caller and rebind the repositories to it.
type LedgerService struct {
	assetRepository             *repositories.GormRepository[models.AssetModel, domain.Asset]
	ledgerAccountRepository     *repositories.GormRepository[models.LedgerAccountModel, domain.LedgerAccount]
	ledgerTransactionRepository *repositories.GormRepository[models.LedgerTransactionModel, domain.LedgerTransaction]
	ledgerEntryRepository       *repositories.GormRepository[models.LedgerEntryModel, domain.LedgerEntry]
}

func NewLedgerService(
	assetRepository *repositories.GormRepository[models.AssetModel, domain.Asset],
	ledgerAccountRepository *repositories.GormRepository[models.LedgerAccountModel, domain.LedgerAccount],
	ledgerTransactionRepository *repositories.GormRepository[models.LedgerTransactionModel, domain.LedgerTransaction],
	ledgerEntryRepository *repositories.GormRepository[models.LedgerEntryModel, domain.LedgerEntry],
) *LedgerService {
	return &LedgerService{
		assetRepository:             assetRepository,
		ledgerAccountRepository:     ledgerAccountRepository,
		ledgerTransactionRepository: ledgerTransactionRepository,
		ledgerEntryRepository:       ledgerEntryRepository,
	}
}

// ledgerPosting is the validated ledger transaction of a transaction, ready to be persisted
type ledgerPosting struct {
	ledgerTransaction *domain.LedgerTransaction
	entries           []*domain.LedgerEntry
}

// ledgerPostingFailure is a business rejection of the posting (the transaction must be recorded as FAILED), as opposed to
// an IO error, which must roll the database transaction back
type ledgerPostingFailure struct {
	cause error
}

func (e *ledgerPostingFailure) Error() string {
	return "ledger posting failed: " + e.cause.Error()
}

func (e *ledgerPostingFailure) Unwrap() error {
	return e.cause
}

// toTransactionError converts the posting failure into the error returned for the transaction: rejected postings are
// invalid transactions (HTTP 400), while ledger configuration problems are failed transactions (HTTP 422)
func (e *ledgerPostingFailure) toTransactionError(operation domain.TransactionType) error {
	if errors.Is(e.cause, ErrInvalidTransaction) {
		return e.cause
	}
	return &transactionError{operation: operation, message: "failed to post to the ledger", cause: e.cause}
}

// findAsset loads the asset of a transaction inside the database transaction tx
func (s *LedgerService) findAsset(ctx context.Context, tx *gorm.DB, assetID string) (*domain.Asset, error) {
	asset, err := s.assetRepository.WithDB(tx).GetByID(ctx, assetID)
	if err != nil {
		return nil, fmt.Errorf("failed to get transaction asset: %w", err)
	}
	if asset == nil {
		return nil, fmt.Errorf("transaction asset %s not found", assetID)
	}

	return asset, nil
}

// prepare builds and validates the posting of a transaction whose balance effect was already applied in memory.
// It returns a *ledgerPostingFailure when the posting is rejected and any other error on IO failures.
func (s *LedgerService) prepare(ctx context.Context, tx *gorm.DB, transaction *domain.Transaction) (*ledgerPosting, error) {
	asset := transaction.Asset
	if asset == nil {
		var err error
		if asset, err = s.findAsset(ctx, tx, transaction.AssetID); err != nil {
			return nil, err
		}
	}

	ledgerTransaction := &domain.LedgerTransaction{
		ID:            uuid.NewString(),
		TransactionID: transaction.ID,
		Status:        domain.LEDGER_TRANSACTION_POSTED,
		Description:   transaction.Description,
	}

	var (
		entries []*domain.LedgerEntry
		err     error
	)
	if transaction.Type == domain.TRANSACTION_REVERSAL {
		entries, err = s.buildReversal(ctx, tx, transaction, ledgerTransaction)
	} else {
		entries, err = s.buildEntries(ctx, tx, transaction, asset, ledgerTransaction.ID)
	}
	if err != nil {
		return nil, err
	}

	if err := validateLedgerEntries(entries); err != nil {
		return nil, &ledgerPostingFailure{cause: fmt.Errorf("%w: %w", ErrLedgerNotConfigured, err)}
	}

	return &ledgerPosting{ledgerTransaction: ledgerTransaction, entries: entries}, nil
}

func (s *LedgerService) buildEntries(
	ctx context.Context,
	tx *gorm.DB,
	transaction *domain.Transaction,
	asset *domain.Asset,
	ledgerTransactionID string,
) ([]*domain.LedgerEntry, error) {
	lines, err := buildPostingLines(transaction.Type, asset.Type, transaction.SourceWallet, transaction.DestinationWallet)
	if err != nil {
		return nil, &ledgerPostingFailure{cause: err}
	}

	ledgerAccountRepo := s.ledgerAccountRepository.WithDB(tx)
	accountsByCode := make(map[string]*domain.LedgerAccount)
	for _, code := range postingLedgerAccountCodes(lines, asset.Code) {
		account, err := ledgerAccountRepo.FindOne(ctx, &domain.LedgerAccount{Code: code})
		if err != nil {
			return nil, fmt.Errorf("failed to get ledger account %s: %w", code, err)
		}
		if account != nil {
			accountsByCode[code] = account
		}
	}

	entries, err := buildLedgerEntries(ledgerTransactionID, asset, transaction.Amount, lines, accountsByCode)
	if err != nil {
		return nil, &ledgerPostingFailure{cause: err}
	}
	return entries, nil
}

// buildReversal inverts the entries of the posted ledger transaction of the original transaction
func (s *LedgerService) buildReversal(
	ctx context.Context,
	tx *gorm.DB,
	transaction *domain.Transaction,
	ledgerTransaction *domain.LedgerTransaction,
) ([]*domain.LedgerEntry, error) {
	original, err := s.ledgerTransactionRepository.WithDB(tx).FindOne(ctx, &domain.LedgerTransaction{
		TransactionID: *transaction.ReversalOriginID,
		Status:        domain.LEDGER_TRANSACTION_POSTED,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get the ledger transaction of the original transaction: %w", err)
	}
	if original == nil {
		return nil, &ledgerPostingFailure{cause: &transactionValidationError{
			message: "the original transaction has no posted ledger transaction, so it cannot be reversed"}}
	}

	originalEntries, err := s.ledgerEntryRepository.WithDB(tx).FindAll(ctx,
		&domain.LedgerEntry{LedgerTransactionID: original.ID},
		repositories.Join(models.LedgerEntryAssociations.LedgerAccount))
	if err != nil {
		return nil, fmt.Errorf("failed to get the entries of the original ledger transaction: %w", err)
	}

	ledgerTransaction.ReversalOriginID = &original.ID
	return buildReversalEntries(ledgerTransaction.ID, originalEntries), nil
}

// persist saves the ledger transaction as POSTED, with its entries, once the transaction itself was saved
func (s *LedgerService) persist(ctx context.Context, tx *gorm.DB, posting *ledgerPosting) error {
	postedAt := time.Now()
	posting.ledgerTransaction.PostedAt = &postedAt

	if err := s.ledgerTransactionRepository.WithDB(tx).Create(ctx, posting.ledgerTransaction); err != nil {
		return fmt.Errorf("failed to create ledger transaction: %w", err)
	}

	ledgerEntryRepo := s.ledgerEntryRepository.WithDB(tx)
	for _, entry := range posting.entries {
		if err := ledgerEntryRepo.Create(ctx, entry); err != nil {
			return fmt.Errorf("failed to create ledger entry %d: %w", entry.Sequence, err)
		}
	}

	return nil
}
