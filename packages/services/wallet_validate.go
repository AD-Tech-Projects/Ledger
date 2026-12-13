package services

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/services/helpers"
)

type walletValidationError struct {
	message string
}

func (e *walletValidationError) Error() string {
	return "WalletValidationError:" + e.message
}

func (e *walletValidationError) Unwrap() error {
	return ErrInvalidWallet
}

// CreateWalletInput is the request to open a wallet. The owner is either an existing one (OwnerID) or the identity of the
// one to be found or created (Owner), never both.
type CreateWalletInput struct {
	OwnerID   string
	Owner     *domain.Owner
	Status    domain.WalletStatus
	Type      domain.WalletType
	AssetCode string
	AccountID *string // optional external account, required by the CHECKING_EXTERNAL and CRYPTO_EXTERNAL types
}

func hasOwnerIdentity(owner *domain.Owner) bool {
	return owner != nil && (owner.UniqueIdentifier != "" || owner.Type != "" || owner.CountryCode != "")
}

// validateCreateWalletInput checks that the owner is informed in exactly one way and canonicalizes the external account id
// NOTE - it changes the received input (trimmed owner id and canonical account id)
func validateCreateWalletInput(input *CreateWalletInput) error {
	if input == nil {
		return &walletValidationError{message: "wallet is required"}
	}

	input.OwnerID = strings.TrimSpace(input.OwnerID)
	hasOwnerID := input.OwnerID != ""
	hasIdentity := hasOwnerIdentity(input.Owner)
	isSameOwner := input.Owner != nil && input.OwnerID == input.Owner.ID
	switch {
	case hasOwnerID && hasIdentity && !isSameOwner:
		return &walletValidationError{message: "owner id and owner identity must refer to the same owner"}
	case !hasOwnerID && !hasIdentity:
		return &walletValidationError{message: "owner id or owner identity is required"}
	}

	if input.AccountID != nil {
		canonicalAccountID, err := helpers.CanonicalUUID(strings.TrimSpace(*input.AccountID))
		if err != nil {
			return &walletValidationError{message: "external account id must be a valid UUID"}
		}
		input.AccountID = &canonicalAccountID
	}

	return nil
}

// walletTypeAccountKinds defines the kind of external account that the wallet types need
var walletTypeAccountKinds = map[domain.WalletType]domain.AccountKind{
	domain.WALLET_CHECKING_EXTERNAL: domain.ACCOUNT_BANK,
	domain.WALLET_CRYPTO_EXTERNAL:   domain.ACCOUNT_CRYPTO,
}

// validateWalletAccount checks the external account linked to the wallet: it must be the informed one, belong to the
// owner of the wallet and have the kind required by the wallet type
func validateWalletAccount(wallet *domain.Wallet, account *domain.Account) error {
	if wallet == nil || wallet.AccountID == nil {
		return nil
	}
	if account == nil || account.ID != *wallet.AccountID {
		return &walletValidationError{message: "external account must be loaded"}
	}
	if account.OwnerID != wallet.OwnerID {
		return &walletValidationError{message: "external account must belong to the owner of the wallet"}
	}
	if requiredKind, hasRequiredKind := walletTypeAccountKinds[wallet.Type]; hasRequiredKind && account.Kind != requiredKind {
		return &walletValidationError{message: fmt.Sprintf("wallet type %s requires a %s external account", wallet.Type, requiredKind)}
	}

	return nil
}

func validateWallet(wallet *domain.Wallet) error {
	if wallet == nil {
		return &walletValidationError{message: "wallet is required"}
	}

	if wallet.OwnerID == "" {
		return &walletValidationError{message: "owner id is required"}
	}
	if _, err := uuid.Parse(wallet.OwnerID); err != nil {
		return &walletValidationError{message: "owner id must be a valid UUID"}
	}

	if wallet.AssetID == "" {
		return &walletValidationError{message: "asset id is required"}
	}
	if _, err := uuid.Parse(wallet.AssetID); err != nil {
		return &walletValidationError{message: "asset id must be a valid UUID"}
	}

	if wallet.Status != domain.WALLET_ACTIVE && wallet.Status != domain.WALLET_INACTIVE {
		return &walletValidationError{message: "wallet status is invalid"}
	}

	accountRule, ok := walletTypeAccountRules[wallet.Type]
	if !ok {
		return &walletValidationError{message: "wallet type is invalid"}
	}

	switch {
	case accountRule == accountRequired && wallet.AccountID == nil:
		return &walletValidationError{message: "wallet type requires an external account"}
	case accountRule == accountForbidden && wallet.AccountID != nil:
		return &walletValidationError{message: "wallet type does not accept an external account"}
	}
	if wallet.AccountID != nil {
		if _, err := uuid.Parse(*wallet.AccountID); err != nil {
			return &walletValidationError{message: "external account id must be a valid UUID"}
		}
	}

	return nil
}

type accountRequirement int

const (
	accountForbidden accountRequirement = iota // The wallet must not be linked to an external account
	accountOptional                            // The wallet may be linked to an external account
	accountRequired                            // The wallet must be linked to an external account
)

// walletTypeAccountRules defines the supported wallet types and whether each one must, may or must not be linked to an external account
var walletTypeAccountRules = map[domain.WalletType]accountRequirement{
	domain.WALLET_CHECKING_CUSTODY:  accountOptional, // external account that receives funds
	domain.WALLET_CHECKING_EXTERNAL: accountRequired, // bank account outside the platform that receives the payments
	domain.WALLET_SAVINGS:           accountForbidden,
	domain.WALLET_INVESTMENT:        accountOptional, // external account that receives investment returns
	domain.WALLET_CRYPTO_CUSTODY:    accountForbidden,
	domain.WALLET_CRYPTO_EXTERNAL:   accountRequired, // crypto address outside the platform that receives the transfers
}

func validateHoldBalance(wallet *domain.Wallet, amount int64) error {
	if err := validateAmount(amount); err != nil {
		return err
	}
	if wallet.HoldBalance < amount {
		return errors.New("insufficient hold balance")
	}

	return nil
}

func validateReservedBalance(wallet *domain.Wallet, amount int64) error {
	if err := validateAmount(amount); err != nil {
		return err
	}
	if wallet.ReservedBalance < amount {
		return errors.New("insufficient reserved balance")
	}

	return nil
}

func validateFreeBalance(wallet *domain.Wallet, amount int64) error {
	if err := validateAmount(amount); err != nil {
		return err
	}
	if wallet.FreeBalance < amount {
		return errors.New("insufficient free balance")
	}

	return nil
}

func validateAmount(amount int64) error {
	if amount <= 0 {
		return errors.New("amount must be greater than zero")
	}

	return nil
}

// ErrBalanceLimitExceeded is returned when a balance, or the total of the wallet, would exceed the largest int64
var ErrBalanceLimitExceeded = errors.New("balance limit exceeded")

// validateBalanceIncrease rejects an increase that would overflow the int64 balance
func validateBalanceIncrease(balance int64, amount int64, state string) error {
	if balance > math.MaxInt64-amount {
		return fmt.Errorf("%w: %s balance overflow", ErrBalanceLimitExceeded, state)
	}

	return nil
}

// validateWalletCapacity rejects a credit that would make the total of the wallet (free, reserved and hold) exceed an int64,
// so the limit does not depend on how the balance is split between the states
func validateWalletCapacity(wallet *domain.Wallet, amount int64) error {
	if err := validateAmount(amount); err != nil {
		return err
	}

	remaining := math.MaxInt64 - amount
	for _, balance := range []int64{wallet.FreeBalance, wallet.ReservedBalance, wallet.HoldBalance} {
		if balance > remaining {
			return fmt.Errorf("%w: the total balance of wallet %s would overflow", ErrBalanceLimitExceeded, wallet.ID)
		}
		remaining -= balance
	}

	return nil
}
