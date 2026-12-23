package handlers

import (
	"errors"
	"net/http"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/services"
	"github.com/gin-gonic/gin"
)

type WalletHandler struct {
	walletService *services.WalletService
}

func NewWalletHandler(walletService *services.WalletService) *WalletHandler {
	return &WalletHandler{walletService: walletService}
}

type createWalletOwnerRequestData struct {
	ID               string             `json:"id" format:"uuid"` // existing owner, alternative to the identity fields
	UniqueIdentifier string             `json:"uniqueIdentifier" example:"123.456.789-09"`
	OwnerType        domain.OwnerType   `json:"ownerType" example:"INDIVIDUAL"`
	CountryCode      domain.CountryCode `json:"countryCode" example:"BR"`
}

type createWalletRequestData struct {
	Status     domain.WalletStatus `json:"status" example:"ACTIVE"`
	WalletType domain.WalletType   `json:"walletType" example:"CHECKING_CUSTODY"`
	AssetCode  domain.AssetCode    `json:"assetCode" example:"BRL"`
	AccountID  *string             `json:"accountId" format:"uuid"`
}

type createWalletRequestBody struct {
	Owner  createWalletOwnerRequestData `json:"owner"`
	Wallet createWalletRequestData      `json:"wallet"`
}

var CreateWalletDocs = RouteDocs{
	Tag:         "Wallets",
	Summary:     "Create a wallet",
	Description: "Inform an existing owner by owner.id, or the owner identity fields (the owner is created when it does not exist). CHECKING_EXTERNAL and CRYPTO_EXTERNAL wallets require accountId, an external account of the same owner.",
	Request:     createWalletRequestBody{},
	HasBody:     true,
	Success:     ResponseDocs{Status: http.StatusCreated, Description: "Wallet created", Body: domain.Wallet{}},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid wallet, owner, asset, account or request body",
		http.StatusNotFound:   "Asset, owner or external account not found",
		http.StatusConflict:   "An active wallet of the same asset, owner and type already exists",
	},
}

func (h *WalletHandler) Create(c *gin.Context) {
	log := logger.WithContext("WalletHandler.create")
	log.Info("creating wallet")

	body, ok := decodeRequestBody[createWalletRequestBody](c)
	if !ok {
		log.Error("wallet creation rejected: invalid request body")
		return
	}

	createdWallet, err := h.walletService.Create(c.Request.Context(), services.CreateWalletInput{
		OwnerID: body.Owner.ID,
		Owner: &domain.Owner{
			UniqueIdentifier: body.Owner.UniqueIdentifier,
			Type:             body.Owner.OwnerType,
			CountryCode:      body.Owner.CountryCode,
		},
		Status:    body.Wallet.Status,
		Type:      body.Wallet.WalletType,
		AssetCode: string(body.Wallet.AssetCode),
		AccountID: body.Wallet.AccountID,
	})
	if err != nil {
		log.Error(err)
		switch {
		case errors.Is(err, services.ErrInvalidWallet), errors.Is(err, services.ErrInvalidOwner),
			errors.Is(err, services.ErrInvalidAsset), errors.Is(err, services.ErrInvalidAccount):
			writeBadRequest(c, err)
		case errors.Is(err, services.ErrWalletAlreadyExists):
			writeConflict(c, err)
		case errors.Is(err, services.ErrAssetNotFound), errors.Is(err, services.ErrOwnerNotFound),
			errors.Is(err, services.ErrAccountNotFound):
			writeNotFound(c, err)
		default:
			writeInternalServerError(c, err)
		}
		return
	}

	log.Info("wallet created successfully")
	encodeJSONResponse(c, http.StatusCreated, createdWallet)
}

type listWalletsRequestQuery struct {
	ID         string              `query:"id" format:"uuid"`
	Status     domain.WalletStatus `query:"status"`
	WalletType domain.WalletType   `query:"walletType"`
	AssetID    string              `query:"assetId" format:"uuid"`
	OwnerID    string              `query:"ownerId" format:"uuid"`
}

var ListWalletsDocs = RouteDocs{
	Tag:     "Wallets",
	Summary: "List wallets",
	Request: listWalletsRequestQuery{},
	Success: ResponseDocs{Status: http.StatusOK, Description: "Wallets found", Body: []domain.Wallet{}},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid filter",
	},
}

func (h *WalletHandler) List(c *gin.Context) {
	log := logger.WithContext("WalletHandler.list")
	log.Info("listing wallets")
	filter := &domain.Wallet{
		ID:      c.Query("id"),
		Status:  domain.WalletStatus(c.Query("status")),
		Type:    domain.WalletType(c.Query("walletType")),
		AssetID: c.Query("assetId"),
		OwnerID: c.Query("ownerId"),
	}
	wallets, err := h.walletService.GetAll(c.Request.Context(), filter)
	if err != nil {
		log.Error(err)
		if errors.Is(err, services.ErrInvalidWallet) {
			writeBadRequest(c, err)
			return
		}
		writeInternalServerError(c, err)
		return
	}

	log.Info("wallets listed successfully")
	encodeJSONResponse(c, http.StatusOK, wallets)
}

var GetWalletDocs = RouteDocs{
	Tag:         "Wallets",
	Summary:     "Get a wallet",
	Description: "Includes its asset, owner and external account.",
	Request:     idRequestPath{},
	Success:     ResponseDocs{Status: http.StatusOK, Description: "Wallet found", Body: domain.Wallet{}},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid id",
		http.StatusNotFound:   "Wallet not found",
	},
}

func (h *WalletHandler) GetById(c *gin.Context) {
	log := logger.WithContext("WalletHandler.getById")
	log.Info("getting wallet by id")
	wallet, err := h.walletService.GetById(c.Request.Context(), c.Param("id"))
	if err != nil {
		log.Error(err)
		if errors.Is(err, services.ErrInvalidWallet) {
			writeBadRequest(c, err)
			return
		}
		if errors.Is(err, services.ErrWalletNotFound) {
			writeNotFound(c, err)
			return
		}

		writeInternalServerError(c, err)
		return
	}

	log.Info("wallet retrieved successfully")
	encodeJSONResponse(c, http.StatusOK, wallet)
}

var DeactivateWalletDocs = RouteDocs{
	Tag:         "Wallets",
	Summary:     "Deactivate a wallet",
	Description: "The wallet becomes INACTIVE and its history is preserved.",
	Request:     idRequestPath{},
	Success:     ResponseDocs{Status: http.StatusNoContent, Description: "Wallet deactivated"},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid id",
		http.StatusNotFound:   "Wallet not found",
	},
}

func (h *WalletHandler) Deactivate(c *gin.Context) {
	log := logger.WithContext("WalletHandler.deactivate")
	log.Info("deactivating wallet")
	if err := h.walletService.Deactivate(c.Request.Context(), c.Param("id")); err != nil {
		log.Error(err)
		if errors.Is(err, services.ErrInvalidWallet) {
			writeBadRequest(c, err)
			return
		}
		if errors.Is(err, services.ErrWalletNotFound) {
			writeNotFound(c, err)
			return
		}

		writeInternalServerError(c, err)
		return
	}

	log.Info("wallet deactivated successfully")
	c.Status(http.StatusNoContent)
}

var ActivateWalletDocs = RouteDocs{
	Tag:         "Wallets",
	Summary:     "Activate a wallet",
	Description: "The wallet becomes ACTIVE again. Duplicate active wallet types are rejected.",
	Request:     idRequestPath{},
	Success:     ResponseDocs{Status: http.StatusNoContent, Description: "Wallet activated"},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid id",
		http.StatusNotFound:   "Wallet not found",
		http.StatusConflict:   "An active wallet of the same asset, owner and type already exists",
	},
}

func (h *WalletHandler) Activate(c *gin.Context) {
	log := logger.WithContext("WalletHandler.activate")
	log.Info("activating wallet")
	if err := h.walletService.Activate(c.Request.Context(), c.Param("id")); err != nil {
		log.Error(err)
		switch {
		case errors.Is(err, services.ErrInvalidWallet):
			writeBadRequest(c, err)
		case errors.Is(err, services.ErrWalletNotFound):
			writeNotFound(c, err)
		case errors.Is(err, services.ErrWalletAlreadyExists):
			writeConflict(c, err)
		default:
			writeInternalServerError(c, err)
		}
		return
	}

	log.Info("wallet activated successfully")
	c.Status(http.StatusNoContent)
}
