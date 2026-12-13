package handlers

import (
	"errors"
	"net/http"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/gin-gonic/gin"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/services"
)

type AssetHandler struct {
	assetService *services.AssetService
}

func NewAssetHandler(assetService *services.AssetService) *AssetHandler {
	return &AssetHandler{assetService: assetService}
}

type createAssetRequestBody struct {
	Name          string             `json:"name" example:"Bitcoin"`
	AssetType     domain.AssetType   `json:"assetType" example:"CRYPTO"`
	Status        domain.AssetStatus `json:"status" example:"ACTIVE"`
	Code          domain.AssetCode   `json:"code" example:"BTC"`
	DecimalPlaces uint8              `json:"decimalPlaces" example:"4" minimum:"0" maximum:"18"`
}

var CreateAssetDocs = RouteDocs{
	Tag:         "Assets",
	Summary:     "Create an asset",
	Description: "Also creates the ledger accounts of the asset (chart of accounts), in the same database transaction. At most 9 decimal places, except for the assets of high unit value (ETH), which accept up to 18.",
	Request:     createAssetRequestBody{},
	HasBody:     true,
	Success:     ResponseDocs{Status: http.StatusCreated, Description: "Asset created", Body: domain.Asset{}},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid asset or request body",
		http.StatusConflict:   "Asset code already registered",
	},
}

func (h *AssetHandler) Create(c *gin.Context) {
	log := logger.WithContext("AssetHandler.create")
	log.Info("creating asset")

	body, ok := decodeRequestBody[createAssetRequestBody](c)
	if !ok {
		log.Error("asset creation rejected: invalid request body")
		return
	}

	createdAsset, err := h.assetService.Create(c.Request.Context(), &domain.Asset{
		Name:          body.Name,
		Type:          body.AssetType,
		Status:        body.Status,
		Code:          body.Code,
		DecimalPlaces: body.DecimalPlaces,
	})
	if err != nil {
		log.Error(err)
		switch {
		case errors.Is(err, services.ErrInvalidAsset):
			writeBadRequest(c, err)
		case errors.Is(err, services.ErrAssetAlreadyExists):
			writeConflict(c, err)
		default:
			writeInternalServerError(c, err)
		}
		return
	}

	log.Info("asset created successfully")
	encodeJSONResponse(c, http.StatusCreated, createdAsset)
}
