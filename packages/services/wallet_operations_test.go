package services

import (
	"math"
	"testing"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

func TestWalletBalanceOperations(t *testing.T) {
	tests := []struct {
		name      string
		free      int64
		hold      int64
		operation func(*domain.Wallet) error
		wantErr   bool
		wantFree  int64
		wantHold  int64
	}{
		{"increase free", 10, 0, func(w *domain.Wallet) error { return increaseFreeBalance(w, 40) }, false, 50, 0},
		{"decrease free", 100, 0, func(w *domain.Wallet) error { return decreaseFreeBalance(w, 40) }, false, 60, 0},
		{"decrease free with insufficient free balance", 30, 0, func(w *domain.Wallet) error { return decreaseFreeBalance(w, 40) }, true, 30, 0},
		{"increase free with zero amount", 10, 0, func(w *domain.Wallet) error { return increaseFreeBalance(w, 0) }, true, 10, 0},
		{"move free to hold", 100, 0, func(w *domain.Wallet) error { return moveFreeBalanceToHold(w, 40) }, false, 60, 40},
		{"move free to hold with insufficient free balance", 30, 0, func(w *domain.Wallet) error { return moveFreeBalanceToHold(w, 40) }, true, 30, 0},
		{"move hold to free", 0, 40, func(w *domain.Wallet) error { return moveHoldBalanceToFree(w, 40) }, false, 40, 0},
		{"move hold to free with insufficient hold balance", 0, 30, func(w *domain.Wallet) error { return moveHoldBalanceToFree(w, 40) }, true, 0, 30},
		{"increase hold", 0, 10, func(w *domain.Wallet) error { return increaseHoldBalance(w, 40) }, false, 0, 50},
		{"decrease hold", 0, 50, func(w *domain.Wallet) error { return decreaseHoldBalance(w, 40) }, false, 0, 10},
		{"decrease hold with insufficient hold balance", 0, 30, func(w *domain.Wallet) error { return decreaseHoldBalance(w, 40) }, true, 0, 30},
		{"zero amount", 100, 100, func(w *domain.Wallet) error { return moveFreeBalanceToHold(w, 0) }, true, 100, 100},
		{"negative amount", 100, 100, func(w *domain.Wallet) error { return increaseHoldBalance(w, -1) }, true, 100, 100},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := domain.Wallet{ID: "wallet", Status: domain.WALLET_ACTIVE, FreeBalance: test.free, HoldBalance: test.hold}

			err := test.operation(&wallet)
			if (err != nil) != test.wantErr {
				t.Fatalf("unexpected error result: wantErr=%v err=%v", test.wantErr, err)
			}
			if wallet.FreeBalance != test.wantFree || wallet.HoldBalance != test.wantHold {
				t.Fatalf("unexpected balances: free=%d hold=%d", wallet.FreeBalance, wallet.HoldBalance)
			}
		})
	}
}

func TestWalletReservedBalanceOperations(t *testing.T) {
	tests := []struct {
		name         string
		free         int64
		reserved     int64
		operation    func(*domain.Wallet) error
		wantErr      bool
		wantFree     int64
		wantReserved int64
	}{
		{"move free to reserved", 100, 0, func(w *domain.Wallet) error { return moveFreeBalanceToReserved(w, 40) }, false, 60, 40},
		{"move free to reserved with insufficient free balance", 30, 0, func(w *domain.Wallet) error { return moveFreeBalanceToReserved(w, 40) }, true, 30, 0},
		{"move reserved to free", 0, 40, func(w *domain.Wallet) error { return moveReservedBalanceToFree(w, 40) }, false, 40, 0},
		{"move reserved to free with insufficient reserved balance", 0, 30, func(w *domain.Wallet) error { return moveReservedBalanceToFree(w, 40) }, true, 0, 30},
		{"negative amount", 100, 100, func(w *domain.Wallet) error { return moveReservedBalanceToFree(w, -1) }, true, 100, 100},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := domain.Wallet{ID: "wallet", Status: domain.WALLET_ACTIVE, FreeBalance: test.free, ReservedBalance: test.reserved}

			err := test.operation(&wallet)
			if (err != nil) != test.wantErr {
				t.Fatalf("unexpected error result: wantErr=%v err=%v", test.wantErr, err)
			}
			if wallet.FreeBalance != test.wantFree || wallet.ReservedBalance != test.wantReserved || wallet.HoldBalance != 0 {
				t.Fatalf("unexpected balances: free=%d reserved=%d hold=%d", wallet.FreeBalance, wallet.ReservedBalance, wallet.HoldBalance)
			}
		})
	}
}

func TestWalletRoundTripKeepsBalance(t *testing.T) {
	wallet := domain.Wallet{ID: "wallet", Status: domain.WALLET_ACTIVE, FreeBalance: 100}

	if err := moveFreeBalanceToHold(&wallet, 40); err != nil {
		t.Fatal(err)
	}
	if err := moveHoldBalanceToFree(&wallet, 40); err != nil {
		t.Fatal(err)
	}

	if wallet.FreeBalance != 100 || wallet.HoldBalance != 0 {
		t.Fatalf("unexpected balances: free=%d hold=%d", wallet.FreeBalance, wallet.HoldBalance)
	}
}

// # Main Flux
func TestWalletBalanceOperationsAtInt64Boundaries(t *testing.T) {
	tests := []struct {
		name      string
		start     balances
		operation func(*domain.Wallet) error
		want      balances
	}{
		{"increase free up to the largest balance", balances{free: math.MaxInt64 - 1}, func(w *domain.Wallet) error { return increaseFreeBalance(w, 1) }, balances{free: math.MaxInt64}},
		{"increase free by the largest amount", balances{}, func(w *domain.Wallet) error { return increaseFreeBalance(w, math.MaxInt64) }, balances{free: math.MaxInt64}},
		{"decrease the largest free balance to zero", balances{free: math.MaxInt64}, func(w *domain.Wallet) error { return decreaseFreeBalance(w, math.MaxInt64) }, balances{}},
		{"move the largest free balance to reserved", balances{free: math.MaxInt64}, func(w *domain.Wallet) error { return moveFreeBalanceToReserved(w, math.MaxInt64) }, balances{reserved: math.MaxInt64}},
		{"move free to reserved up to the largest reserved balance", balances{free: 5, reserved: math.MaxInt64 - 5}, func(w *domain.Wallet) error { return moveFreeBalanceToReserved(w, 5) }, balances{reserved: math.MaxInt64}},
		{"move the largest reserved balance to free", balances{reserved: math.MaxInt64}, func(w *domain.Wallet) error { return moveReservedBalanceToFree(w, math.MaxInt64) }, balances{free: math.MaxInt64}},
		{"move reserved to free up to the largest free balance", balances{free: math.MaxInt64 - 5, reserved: 5}, func(w *domain.Wallet) error { return moveReservedBalanceToFree(w, 5) }, balances{free: math.MaxInt64}},
		{"move the largest free balance to hold", balances{free: math.MaxInt64}, func(w *domain.Wallet) error { return moveFreeBalanceToHold(w, math.MaxInt64) }, balances{hold: math.MaxInt64}},
		{"move free to hold up to the largest hold balance", balances{free: 5, hold: math.MaxInt64 - 5}, func(w *domain.Wallet) error { return moveFreeBalanceToHold(w, 5) }, balances{hold: math.MaxInt64}},
		{"increase hold up to the largest balance", balances{hold: math.MaxInt64 - 1}, func(w *domain.Wallet) error { return increaseHoldBalance(w, 1) }, balances{hold: math.MaxInt64}},
		{"decrease the largest hold balance to zero", balances{hold: math.MaxInt64}, func(w *domain.Wallet) error { return decreaseHoldBalance(w, math.MaxInt64) }, balances{}},
		{"move the largest hold balance to free", balances{hold: math.MaxInt64}, func(w *domain.Wallet) error { return moveHoldBalanceToFree(w, math.MaxInt64) }, balances{free: math.MaxInt64}},
		{"move hold to free up to the largest free balance", balances{free: math.MaxInt64 - 5, hold: 5}, func(w *domain.Wallet) error { return moveHoldBalanceToFree(w, 5) }, balances{free: math.MaxInt64}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := newTestWallet("wallet", domain.WALLET_SAVINGS, &test.start)

			if err := test.operation(wallet); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			assertBalances(t, "wallet", wallet, &test.want)
		})
	}
}

// # Failures
func TestWalletBalanceOperationsRejectOverflowKeepingWalletUnchanged(t *testing.T) {
	tests := []struct {
		name      string
		start     balances
		operation func(*domain.Wallet) error
	}{
		{"increase free above the largest balance", balances{free: math.MaxInt64}, func(w *domain.Wallet) error { return increaseFreeBalance(w, 1) }},
		{"increase free with a sum above the largest balance", balances{free: math.MaxInt64 - 10}, func(w *domain.Wallet) error { return increaseFreeBalance(w, 11) }},
		{"increase free by the largest amount over a balance", balances{free: 1}, func(w *domain.Wallet) error { return increaseFreeBalance(w, math.MaxInt64) }},
		{"move free to reserved above the largest reserved balance", balances{free: 100, reserved: math.MaxInt64}, func(w *domain.Wallet) error { return moveFreeBalanceToReserved(w, 1) }},
		{"move reserved to free above the largest free balance", balances{free: math.MaxInt64, reserved: 100}, func(w *domain.Wallet) error { return moveReservedBalanceToFree(w, 1) }},
		{"move free to hold above the largest hold balance", balances{free: 100, hold: math.MaxInt64}, func(w *domain.Wallet) error { return moveFreeBalanceToHold(w, 1) }},
		{"increase hold above the largest balance", balances{hold: math.MaxInt64}, func(w *domain.Wallet) error { return increaseHoldBalance(w, 1) }},
		{"move hold to free above the largest free balance", balances{free: math.MaxInt64, hold: 100}, func(w *domain.Wallet) error { return moveHoldBalanceToFree(w, 1) }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallet := newTestWallet("wallet", domain.WALLET_SAVINGS, &test.start)

			if err := test.operation(wallet); err == nil {
				t.Fatal("expected an overflow error, got none")
			}

			assertBalances(t, "wallet", wallet, &test.start)
		})
	}
}

func TestWalletBalanceOperationsRejectInvalidAmountsKeepingWalletUnchanged(t *testing.T) {
	operations := []struct {
		name string
		run  func(*domain.Wallet, int64) error
	}{
		{"increase free", increaseFreeBalance},
		{"decrease free", decreaseFreeBalance},
		{"move free to reserved", moveFreeBalanceToReserved},
		{"move reserved to free", moveReservedBalanceToFree},
		{"move free to hold", moveFreeBalanceToHold},
		{"increase hold", increaseHoldBalance},
		{"decrease hold", decreaseHoldBalance},
		{"move hold to free", moveHoldBalanceToFree},
	}
	amounts := []struct {
		name   string
		amount int64
	}{{"zero", 0}, {"negative", -1}, {"smallest int64", math.MinInt64}}

	for _, operation := range operations {
		for _, amount := range amounts {
			t.Run(operation.name+"/"+amount.name, func(t *testing.T) {
				start := balances{free: 100, reserved: 100, hold: 100}
				wallet := newTestWallet("wallet", domain.WALLET_SAVINGS, &start)

				if err := operation.run(wallet, amount.amount); err == nil {
					t.Fatal("expected an invalid amount error, got none")
				}

				assertBalances(t, "wallet", wallet, &start)
			})
		}
	}
}

func TestWalletBalanceOperationsRejectAmountAboveBalanceByOne(t *testing.T) {
	tests := []struct {
		name      string
		operation func(*domain.Wallet, int64) error
		start     balances
	}{
		{"decrease free", decreaseFreeBalance, balances{free: 100}},
		{"move free to reserved", moveFreeBalanceToReserved, balances{free: 100}},
		{"move reserved to free", moveReservedBalanceToFree, balances{reserved: 100}},
		{"move free to hold", moveFreeBalanceToHold, balances{free: 100}},
		{"decrease hold", decreaseHoldBalance, balances{hold: 100}},
		{"move hold to free", moveHoldBalanceToFree, balances{hold: 100}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rejected := newTestWallet("wallet", domain.WALLET_SAVINGS, &test.start)
			accepted := newTestWallet("wallet", domain.WALLET_SAVINGS, &test.start)

			if err := test.operation(rejected, 101); err == nil {
				t.Fatal("expected an insufficient balance error, got none")
			}
			assertBalances(t, "rejected wallet", rejected, &test.start)
			if err := test.operation(accepted, 100); err != nil {
				t.Fatalf("unexpected error moving the whole balance: %v", err)
			}
		})
	}
}
