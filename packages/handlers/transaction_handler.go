package handlers

import (
	"errors"
	"net/http"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/services"
	"github.com/gin-gonic/gin"
)

type TransactionHandler struct {
	transactionService *services.TransactionService
}

func NewTransactionHandler(
	transactionService *services.TransactionService) *TransactionHandler {
	return &TransactionHandler{
		transactionService: transactionService,
	}
}

type createTransactionRequestBody struct {
	Amount              int64                  `json:"amount" example:"10000"`
	TransactionType     domain.TransactionType `json:"transactionType" example:"TRANSFER"`
	SourceWalletID      *string                `json:"sourceWalletId" format:"uuid"`
	DestinationWalletID *string                `json:"destinationWalletId" format:"uuid"`
	ReversalOriginID    *string                `json:"reversalOriginId" format:"uuid"`
	ReferenceID         *string                `json:"referenceId"`
	Description         string                 `json:"description"`
}

var CreateTransactionDocs = RouteDocs{
	Tag:         "Transactions",
	Summary:     "Create and process a transaction",
	Description: "The accepted wallets depend on the transaction type. A REVERSAL requires only reversalOriginId. Transactions rejected by a business rule, after their wallets are loaded, are recorded as FAILED without changing the balances.",
	Request:     createTransactionRequestBody{},
	HasBody:     true,
	Success:     ResponseDocs{Status: http.StatusCreated, Description: "Transaction completed", Body: domain.Transaction{}},
	Failures: map[int]string{
		http.StatusBadRequest:          "Invalid transaction or request body",
		http.StatusNotFound:            "Wallet not found",
		http.StatusUnprocessableEntity: "Balance rule violated or ledger not configured",
	},
}

func (h *TransactionHandler) Create(c *gin.Context) {
	log := logger.WithContext("TransactionHandler.create")
	context := c.Request.Context()
	log.Info("creating transaction")

	transactionPayload, ok := decodeRequestBody[createTransactionRequestBody](c)
	if !ok {
		log.Error("transaction creation rejected: invalid request body")
		return
	}

	createdTransaction, err := h.transactionService.Create(context, services.CreateTransactionInput{
		Amount:              transactionPayload.Amount,
		Type:                transactionPayload.TransactionType,
		SourceWalletID:      transactionPayload.SourceWalletID,
		DestinationWalletID: transactionPayload.DestinationWalletID,
		ReversalOriginID:    transactionPayload.ReversalOriginID,
		ReferenceID:         transactionPayload.ReferenceID,
		Description:         transactionPayload.Description,
	})
	if err != nil {
		log.Error(err)
		switch {
		case errors.Is(err, services.ErrInvalidTransaction):
			writeBadRequest(c, err)
		case errors.Is(err, services.ErrWalletNotFound):
			writeNotFound(c, err)
		case errors.Is(err, services.ErrTransactionFailed), errors.Is(err, services.ErrLedgerNotConfigured):
			writeUnprocessableEntity(c, err)
		default:
			writeInternalServerError(c, err)
		}
		return
	}

	log.Info("transaction created successfully")
	encodeJSONResponse(c, http.StatusCreated, createdTransaction)
}

type listTransactionsRequestQuery struct {
	ID                  string                   `query:"id" format:"uuid"`
	Status              domain.TransactionStatus `query:"status"`
	TransactionType     domain.TransactionType   `query:"transactionType"`
	SourceWalletID      string                   `query:"sourceWalletId" format:"uuid"`
	DestinationWalletID string                   `query:"destinationWalletId" format:"uuid"`
}

var ListTransactionsDocs = RouteDocs{
	Tag:     "Transactions",
	Summary: "List transactions",
	Request: listTransactionsRequestQuery{},
	Success: ResponseDocs{Status: http.StatusOK, Description: "Transactions found", Body: []domain.Transaction{}},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid filter",
	},
}

func (h *TransactionHandler) List(c *gin.Context) {
	log := logger.WithContext("TransactionHandler.list")
	log.Info("listing transactions")
	filter := &domain.Transaction{
		ID:     c.Query("id"),
		Status: domain.TransactionStatus(c.Query("status")),
		Type:   domain.TransactionType(c.Query("transactionType")),
	}
	if sourceWalletID := c.Query("sourceWalletId"); sourceWalletID != "" {
		filter.SourceWallet = &domain.Wallet{ID: sourceWalletID}
	}
	if destinationWalletID := c.Query("destinationWalletId"); destinationWalletID != "" {
		filter.DestinationWallet = &domain.Wallet{ID: destinationWalletID}
	}
	transactions, err := h.transactionService.GetAll(c.Request.Context(), filter)
	if err != nil {
		log.Error(err)
		if errors.Is(err, services.ErrInvalidTransaction) {
			writeBadRequest(c, err)
			return
		}
		writeInternalServerError(c, err)
		return
	}

	log.Info("transactions listed successfully")
	encodeJSONResponse(c, http.StatusOK, transactions)
}

var GetTransactionDocs = RouteDocs{
	Tag:         "Transactions",
	Summary:     "Get a transaction",
	Description: "Includes its wallets and their owners.",
	Request:     idRequestPath{},
	Success:     ResponseDocs{Status: http.StatusOK, Description: "Transaction found", Body: domain.Transaction{}},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid id",
		http.StatusNotFound:   "Transaction not found",
	},
}

func (h *TransactionHandler) GetById(c *gin.Context) {
	log := logger.WithContext("TransactionHandler.getById")
	log.Info("getting transaction by id")
	transaction, err := h.transactionService.GetById(c.Request.Context(), c.Param("id"))
	if err != nil {
		log.Error(err)
		if errors.Is(err, services.ErrInvalidTransaction) {
			writeBadRequest(c, err)
			return
		}
		if errors.Is(err, services.ErrTransactionNotFound) {
			writeNotFound(c, err)
			return
		}

		writeInternalServerError(c, err)
		return
	}

	log.Info("transaction retrieved successfully")
	encodeJSONResponse(c, http.StatusOK, transaction)
}
