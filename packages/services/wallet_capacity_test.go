package services

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

// # Main Flux
func TestValidateWalletCapacityCases(t *testing.T) {
	tests := []struct {
		name   string
		state  balances
		amount int64
	}{
		{"largest amount into an empty wallet", balances{}, math.MaxInt64},
		{"smallest amount", balances{}, 1},
		{"total that reaches the limit split in the three states", balances{free: math.MaxInt64 - 60, reserved: 20, hold: 30}, 10},
		{"total that reaches the limit only with reserved", balances{reserved: math.MaxInt64 - 1}, 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := newTestWallet("wallet", domain.WALLET_SAVINGS, &test.state)

			if err := validateWalletCapacity(wallet, test.amount); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertBalances(t, "wallet", wallet, &test.state)
		})
	}
}

// # Failures
func TestValidateWalletCapacityRejectsTotalsAboveTheLimit(t *testing.T) {
	tests := []struct {
		name   string
		state  balances
		amount int64
	}{
		{"free at the limit", balances{free: math.MaxInt64}, 1},
		{"reserved at the limit", balances{reserved: math.MaxInt64}, 1},
		{"hold at the limit", balances{hold: math.MaxInt64}, 1},
		{"one above the limit in the three states", balances{free: math.MaxInt64 - 60, reserved: 20, hold: 30}, 11},
		{"states that together wrap around", balances{free: math.MaxInt64, reserved: math.MaxInt64, hold: 2}, 1},
		{"largest amount into a wallet with one", balances{hold: 1}, math.MaxInt64},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := newTestWallet("wallet", domain.WALLET_SAVINGS, &test.state)

			if err := validateWalletCapacity(wallet, test.amount); !errors.Is(err, ErrBalanceLimitExceeded) {
				t.Fatalf("expected ErrBalanceLimitExceeded, got %v", err)
			}
			assertBalances(t, "wallet", wallet, &test.state)
		})
	}
}

func TestValidateWalletCapacityRejectsInvalidAmounts(t *testing.T) {
	for _, amount := range []int64{0, -1, math.MinInt64} {
		wallet := newTestWallet("wallet", domain.WALLET_SAVINGS, &balances{free: 5})

		err := validateWalletCapacity(wallet, amount)
		if err == nil || errors.Is(err, ErrBalanceLimitExceeded) {
			t.Fatalf("amount %d: expected an amount error, got %v", amount, err)
		}
		assertBalances(t, "wallet", wallet, &balances{free: 5})
	}
}

// NOTE - the total of the wallet counts, even when the state that receives the funds is empty
func TestApplyTransactionRejectsCreditAboveTheWalletLimit(t *testing.T) {
	const oneETH = 1_000_000_000_000_000_000
	deposit := func(destination *domain.Wallet) *domain.Transaction {
		return testTransaction(domain.TRANSACTION_DEPOSIT, oneETH, nil, destination)
	}
	tests := []struct {
		name   string
		source *balances
		build  func(source, destination *domain.Wallet) *domain.Transaction
	}{
		{"deposit", nil, func(_, destination *domain.Wallet) *domain.Transaction { return deposit(destination) }},
		{"yield", nil, func(_, destination *domain.Wallet) *domain.Transaction {
			return testTransaction(domain.TRANSACTION_YIELD, oneETH, nil, destination)
		}},
		{"sale without buyer", nil, func(_, destination *domain.Wallet) *domain.Transaction {
			return testTransaction(domain.TRANSACTION_SALE, oneETH, nil, destination)
		}},
		{"transfer", &balances{free: oneETH}, func(source, destination *domain.Wallet) *domain.Transaction {
			return testTransaction(domain.TRANSACTION_TRANSFER, oneETH, source, destination)
		}},
		{"reversal of a withdrawal", nil, func(_, destination *domain.Wallet) *domain.Transaction {
			origin := testTransaction(domain.TRANSACTION_WITHDRAWAL, oneETH, destination, nil)
			return &domain.Transaction{Type: domain.TRANSACTION_REVERSAL, Amount: oneETH, ReversalOrigin: origin, DestinationWallet: destination}
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := balances{reserved: 5 * oneETH, hold: 4 * oneETH}
			source := newTestWallet("source", domain.WALLET_CRYPTO_CUSTODY, test.source)
			destination := newTestWallet("destination", domain.WALLET_CRYPTO_CUSTODY, &state)
			transaction := test.build(source, destination)
			transaction.Asset = &domain.Asset{Code: domain.ASSET_ETH, DecimalPlaces: 18}

			err := applyTransaction(transaction)
			if !errors.Is(err, ErrTransactionFailed) || !errors.Is(err, ErrBalanceLimitExceeded) {
				t.Fatalf("expected ErrTransactionFailed and ErrBalanceLimitExceeded, got %v", err)
			}
			if !strings.Contains(err.Error(), "9.223372036854775807 ETH") {
				t.Fatalf("expected the limit in units in the message, got %q", err.Error())
			}
			assertBalances(t, "source", source, test.source)
			assertBalances(t, "destination", destination, &state)
		})
	}
}

func TestBalanceFailureMessageHasNoLimitForOtherFailures(t *testing.T) {
	asset := &domain.Asset{Code: domain.ASSET_ETH, DecimalPlaces: 18}

	for _, message := range []string{
		balanceFailureMessage(asset, errors.New("insufficient free balance")),
		balanceFailureMessage(nil, ErrBalanceLimitExceeded),
	} {
		if message != "failed to apply balance changes" {
			t.Fatalf("message = %q", message)
		}
	}
}
