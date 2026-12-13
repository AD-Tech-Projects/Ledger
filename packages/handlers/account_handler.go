package handlers

import (
	"errors"
	"net/http"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/gin-gonic/gin"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/services"
)

type AccountHandler struct {
	accountService *services.AccountService
}

func NewAccountHandler(accountService *services.AccountService) *AccountHandler {
	return &AccountHandler{accountService: accountService}
}

type createAccountRequestBody struct {
	OwnerID         string             `json:"ownerId" format:"uuid"`
	Kind            domain.AccountKind `json:"kind" example:"BANK"`
	CountryCode     domain.CountryCode `json:"countryCode" example:"BR"`
	Currency        string             `json:"currency" example:"BRL"`
	InstitutionName string             `json:"institutionName"`
	BranchCode      string             `json:"branchCode"`
	AccountNumber   string             `json:"accountNumber"`
	RoutingCode     string             `json:"routingCode"`
	IBAN            string             `json:"iban"`
	BIC             string             `json:"bic"`
	CryptoNetwork   string             `json:"cryptoNetwork"`
	CryptoAddress   string             `json:"cryptoAddress"`
	CryptoMemo      string             `json:"cryptoMemo"`
}

var CreateAccountDocs = RouteDocs{
	Tag:         "Accounts",
	Summary:     "Create an external account",
	Description: "BANK accounts require currency and accountNumber or iban. CRYPTO accounts require cryptoNetwork and cryptoAddress. A kind does not accept the fields of the other.",
	Request:     createAccountRequestBody{},
	HasBody:     true,
	Success:     ResponseDocs{Status: http.StatusCreated, Description: "External account created", Body: domain.Account{}},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid account or request body",
		http.StatusNotFound:   "Owner not found",
	},
}

func (h *AccountHandler) Create(c *gin.Context) {
	log := logger.WithContext("AccountHandler.create")
	log.Info("creating external account")

	body, ok := decodeRequestBody[createAccountRequestBody](c)
	if !ok {
		log.Error("external account creation rejected: invalid request body")
		return
	}

	createdAccount, err := h.accountService.Create(c.Request.Context(), &domain.Account{
		OwnerID:         body.OwnerID,
		Kind:            body.Kind,
		CountryCode:     body.CountryCode,
		Currency:        body.Currency,
		InstitutionName: body.InstitutionName,
		BranchCode:      body.BranchCode,
		AccountNumber:   body.AccountNumber,
		RoutingCode:     body.RoutingCode,
		IBAN:            body.IBAN,
		BIC:             body.BIC,
		CryptoNetwork:   body.CryptoNetwork,
		CryptoAddress:   body.CryptoAddress,
		CryptoMemo:      body.CryptoMemo,
	})
	if err != nil {
		log.Error(err)
		switch {
		case errors.Is(err, services.ErrInvalidAccount), errors.Is(err, services.ErrInvalidOwner):
			writeBadRequest(c, err)
		case errors.Is(err, services.ErrOwnerNotFound):
			writeNotFound(c, err)
		default:
			writeInternalServerError(c, err)
		}
		return
	}

	log.Info("external account created successfully")
	encodeJSONResponse(c, http.StatusCreated, createdAccount)
}
