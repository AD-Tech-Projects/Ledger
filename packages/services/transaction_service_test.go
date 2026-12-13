package services

import (
	"slices"
	"testing"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

// # Main Flux
func TestWalletByIDCases(t *testing.T) {
	first := "11111111-1111-1111-1111-111111111111"
	second := "22222222-2222-2222-2222-222222222222"
	missing := "33333333-3333-3333-3333-333333333333"
	empty := ""

	tests := []struct {
		name      string
		wallets   func() []*domain.Wallet
		id        *string
		wantIndex int // index of the wallet in the slice that must be returned, -1 for nil
	}{
		{"finds the first wallet", func() []*domain.Wallet { return newTestWalletsWithIDs(first, second) }, &first, 0},
		{"finds the second wallet", func() []*domain.Wallet { return newTestWalletsWithIDs(first, second) }, &second, 1},
		{"wallet that was not locked", func() []*domain.Wallet { return newTestWalletsWithIDs(first, second) }, &missing, -1},
		{"nil id", func() []*domain.Wallet { return newTestWalletsWithIDs(first, second) }, nil, -1},
		{"empty id does not match a wallet", func() []*domain.Wallet { return newTestWalletsWithIDs(first, second) }, &empty, -1},
		{"nil wallets", func() []*domain.Wallet { return nil }, &first, -1},
		{"no wallets", func() []*domain.Wallet { return []*domain.Wallet{} }, &first, -1},
		{"nil id and nil wallets", func() []*domain.Wallet { return nil }, nil, -1},
		{"the first of two wallets with the same id", func() []*domain.Wallet { return newTestWalletsWithIDs(first, first) }, &first, 0},
		{"ids are compared exactly, not case insensitively", func() []*domain.Wallet { return newTestWalletsWithIDs("ABC") }, ptrTo("abc"), -1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			wallets := test.wallets()
			wantIDs := walletIDsOf(wallets)

			got := walletByID(wallets, test.id)

			switch {
			case test.wantIndex < 0 && got != nil:
				t.Fatalf("walletByID = %+v, want nil", got)
			case test.wantIndex >= 0 && got != wallets[test.wantIndex]:
				t.Fatalf("walletByID = %p, want the wallet %d of the slice (%p)", got, test.wantIndex, wallets[test.wantIndex])
			}
			if gotIDs := walletIDsOf(wallets); !slices.Equal(gotIDs, wantIDs) {
				t.Fatalf("wallets changed: got %v, want %v", gotIDs, wantIDs)
			}
		})
	}
}

func TestTransactionAssetIDCases(t *testing.T) {
	tests := []struct {
		name        string
		source      *domain.Wallet
		destination *domain.Wallet
		want        string
	}{
		{"source wallet only", &domain.Wallet{ID: "source", AssetID: "asset-a"}, nil, "asset-a"},
		{"destination wallet only", nil, &domain.Wallet{ID: "destination", AssetID: "asset-b"}, "asset-b"},
		{"both wallets of the same asset", &domain.Wallet{ID: "source", AssetID: "asset-a"}, &domain.Wallet{ID: "destination", AssetID: "asset-a"}, "asset-a"},
		{"source wins when the wallets differ", &domain.Wallet{ID: "source", AssetID: "asset-a"}, &domain.Wallet{ID: "destination", AssetID: "asset-b"}, "asset-a"},
		{"no wallets", nil, nil, ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transaction := &domain.Transaction{SourceWallet: test.source, DestinationWallet: test.destination, AssetID: "untouched"}

			got := transactionAssetID(transaction)

			if got != test.want {
				t.Fatalf("transactionAssetID = %q, want %q", got, test.want)
			}
			if transaction.AssetID != "untouched" || transaction.SourceWallet != test.source || transaction.DestinationWallet != test.destination {
				t.Fatalf("transaction changed: %+v", transaction)
			}
		})
	}
}

// helpers
func newTestWalletsWithIDs(ids ...string) []*domain.Wallet {
	wallets := make([]*domain.Wallet, 0, len(ids))
	for _, id := range ids {
		wallets = append(wallets, &domain.Wallet{ID: id, Status: domain.WALLET_ACTIVE})
	}
	return wallets
}

func walletIDsOf(wallets []*domain.Wallet) []string {
	ids := make([]string, 0, len(wallets))
	for _, wallet := range wallets {
		ids = append(ids, wallet.ID)
	}
	return ids
}

func ptrTo(value string) *string {
	return &value
}
