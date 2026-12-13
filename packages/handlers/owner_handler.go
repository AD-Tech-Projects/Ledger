package handlers

import (
	"errors"
	"net/http"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/gin-gonic/gin"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/services"
)

type OwnerHandler struct {
	ownerService *services.OwnerService
}

func NewOwnerHandler(ownerService *services.OwnerService) *OwnerHandler {
	return &OwnerHandler{ownerService: ownerService}
}

type createOwnerRequestBody struct {
	UniqueIdentifier string             `json:"uniqueIdentifier" example:"123.456.789-09"`
	OwnerType        domain.OwnerType   `json:"ownerType" example:"INDIVIDUAL"`
	CountryCode      domain.CountryCode `json:"countryCode" example:"BR"`
}

var CreateOwnerDocs = RouteDocs{
	Tag:         "Owners",
	Summary:     "Create an owner",
	Description: "The document is accepted with or without punctuation and must be valid for the country and owner type.",
	Request:     createOwnerRequestBody{},
	HasBody:     true,
	Success:     ResponseDocs{Status: http.StatusCreated, Description: "Owner created", Body: domain.Owner{}},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid owner or request body",
		http.StatusConflict:   "Owner already registered",
	},
}

func (h *OwnerHandler) Create(c *gin.Context) {
	log := logger.WithContext("OwnerHandler.create")
	log.Info("creating owner")

	body, ok := decodeRequestBody[createOwnerRequestBody](c)
	if !ok {
		log.Error("owner creation rejected: invalid request body")
		return
	}

	createdOwner, err := h.ownerService.Create(c.Request.Context(), &domain.Owner{
		UniqueIdentifier: body.UniqueIdentifier,
		Type:             body.OwnerType,
		CountryCode:      body.CountryCode,
	})
	if err != nil {
		log.Error(err)
		switch {
		case errors.Is(err, services.ErrInvalidOwner):
			writeBadRequest(c, err)
		case errors.Is(err, services.ErrOwnerAlreadyExists):
			writeConflict(c, err)
		default:
			writeInternalServerError(c, err)
		}
		return
	}

	log.Info("owner created successfully")
	encodeJSONResponse(c, http.StatusCreated, createdOwner)
}
