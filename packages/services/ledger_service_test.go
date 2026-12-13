package services

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

// # Main Flux
func TestLedgerPostingFailureErrorAndUnwrap(t *testing.T) {
	cause := errors.New("account missing")
	failure := &ledgerPostingFailure{cause: cause}

	if got := failure.Error(); !strings.Contains(got, cause.Error()) {
		t.Fatalf("Error() = %q, want it to contain the cause %q", got, cause)
	}
	if failure.Unwrap() != cause {
		t.Fatalf("Unwrap() = %v, want %v", failure.Unwrap(), cause)
	}
	if !errors.Is(failure, cause) {
		t.Fatal("expected errors.Is to find the cause through the failure")
	}
	wrapped := fmt.Errorf("prepare: %w", failure)
	var found *ledgerPostingFailure
	if !errors.As(wrapped, &found) || found != failure {
		t.Fatalf("expected errors.As to find the posting failure through the wrapping, got %v", found)
	}
}

func TestLedgerPostingFailureToTransactionErrorCases(t *testing.T) {
	notConfigured := fmt.Errorf("%w: ledger account 2001-BRL not found", ErrLedgerNotConfigured)
	invalidEntries := fmt.Errorf("%w: %w", ErrLedgerNotConfigured, &ledgerEntryValidationError{message: "debits and credits must be equal"})

	tests := []struct {
		name              string
		cause             error
		operation         domain.TransactionType
		wantInvalid       bool // HTTP 400 (invalid transaction); otherwise HTTP 422 (failed transaction)
		wantSameCause     bool
		wantNotConfigured bool
	}{
		{"posting rejected as an invalid transaction", &transactionValidationError{message: "WITHDRAWAL of an unbacked asset has no counterpart ledger account"},
			domain.TRANSACTION_WITHDRAWAL, true, true, false},
		{"invalid transaction wrapped by another error", fmt.Errorf("posting: %w", &transactionValidationError{message: "no posted ledger transaction"}),
			domain.TRANSACTION_REVERSAL, true, true, false},
		{"ledger account not configured", notConfigured, domain.TRANSACTION_DEPOSIT, false, false, true},
		{"entries rejected by the validation", invalidEntries, domain.TRANSACTION_TRANSFER, false, false, true},
		{"unclassified error", errors.New("unexpected"), domain.TRANSACTION_HOLD, false, false, false},
		{"invalid transaction wins over ledger not configured", fmt.Errorf("%w: %w", ErrLedgerNotConfigured, &transactionValidationError{message: "x"}),
			domain.TRANSACTION_FEE, true, true, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			failure := &ledgerPostingFailure{cause: test.cause}

			err := failure.toTransactionError(test.operation)

			if got := errors.Is(err, ErrInvalidTransaction); got != test.wantInvalid {
				t.Fatalf("errors.Is(err, ErrInvalidTransaction) = %v, want %v (err: %v)", got, test.wantInvalid, err)
			}
			if got := errors.Is(err, ErrTransactionFailed); got != !test.wantInvalid {
				t.Fatalf("errors.Is(err, ErrTransactionFailed) = %v, want %v (err: %v)", got, !test.wantInvalid, err)
			}
			if test.wantSameCause && err != test.cause {
				t.Fatalf("an invalid transaction must be returned as it is, got %v, want %v", err, test.cause)
			}
			if !errors.Is(err, test.cause) {
				t.Fatalf("expected the cause to be preserved, got %v", err)
			}
			if got := errors.Is(err, ErrLedgerNotConfigured); got != test.wantNotConfigured && !test.wantInvalid {
				t.Fatalf("errors.Is(err, ErrLedgerNotConfigured) = %v, want %v", got, test.wantNotConfigured)
			}
			if !test.wantInvalid {
				var transactionErr *transactionError
				if !errors.As(err, &transactionErr) || transactionErr.operation != test.operation {
					t.Fatalf("expected a transaction error of %s, got %v", test.operation, err)
				}
			}
		})
	}
}

// NOTE - the pieces that build the posting decide the status of the response: a posting that is not possible for the
// request is a 400, while a missing or misconfigured ledger account is a 422
func TestLedgerPostingFailuresOfBuildersMapToResponses(t *testing.T) {
	t.Run("unbacked withdrawal is an invalid transaction", func(t *testing.T) {
		source, _ := newTestPostingWallets(true, false)
		_, err := buildPostingLines(domain.TRANSACTION_WITHDRAWAL, domain.ASSET_UNBACKED, source, nil)

		got := (&ledgerPostingFailure{cause: err}).toTransactionError(domain.TRANSACTION_WITHDRAWAL)

		if !errors.Is(got, ErrInvalidTransaction) || errors.Is(got, ErrTransactionFailed) {
			t.Fatalf("expected only ErrInvalidTransaction, got %v", got)
		}
	})

	t.Run("missing ledger account is a failed transaction", func(t *testing.T) {
		asset := newTestLedgerAsset(domain.ASSET_FIAT, domain.ASSET_BRL)
		_, destination := newTestPostingWallets(false, true)
		lines, err := buildPostingLines(domain.TRANSACTION_DEPOSIT, asset.Type, nil, destination)
		if err != nil {
			t.Fatal(err)
		}
		_, err = buildLedgerEntries(testLedgerTransactionID, asset, 10, lines, map[string]*domain.LedgerAccount{})

		got := (&ledgerPostingFailure{cause: err}).toTransactionError(domain.TRANSACTION_DEPOSIT)

		if !errors.Is(got, ErrTransactionFailed) || errors.Is(got, ErrInvalidTransaction) || !errors.Is(got, ErrLedgerNotConfigured) {
			t.Fatalf("expected ErrTransactionFailed wrapping ErrLedgerNotConfigured, got %v", got)
		}
	})
}
