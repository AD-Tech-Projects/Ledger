package handlers

import (
	"errors"
	"net/http"
	"time"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/gin-gonic/gin"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
	"github.com/AD-Tech-Projects/Ledger/packages/services"
)

type AssetPriceHandler struct {
	assetPriceService *services.AssetPriceService
}

func NewAssetPriceHandler(assetPriceService *services.AssetPriceService) *AssetPriceHandler {
	return &AssetPriceHandler{assetPriceService: assetPriceService}
}

type createAssetPriceRequestBody struct {
	AssetCode      string     `json:"assetCode" example:"BTC"`
	QuoteAssetCode string     `json:"quoteAssetCode" example:"USD"`
	Price          int64      `json:"price" example:"9500000" minimum:"1"`
	RecordedAt     *time.Time `json:"recordedAt" format:"date-time" example:"2026-11-12T00:00:00Z"` // RFC3339; defaults to the current time
}

var CreateAssetPriceDocs = RouteDocs{
	Tag:         "Assets",
	Summary:     "Record an asset price",
	Description: "The price is the value of one unit of the asset in the smallest unit of the quote asset. recordedAt is optional and cannot be more than 5 minutes in the future.",
	Request:     createAssetPriceRequestBody{},
	HasBody:     true,
	Success:     ResponseDocs{Status: http.StatusCreated, Description: "Asset price recorded", Body: domain.AssetPrice{}},
	Failures: map[int]string{
		http.StatusBadRequest: "Invalid price or request body",
		http.StatusNotFound:   "Asset not found",
	},
}

func (h *AssetPriceHandler) Create(c *gin.Context) {
	log := logger.WithContext("AssetPriceHandler.create")
	log.Info("creating asset price")

	body, ok := decodeRequestBody[createAssetPriceRequestBody](c)
	if !ok {
		log.Error("asset price creation rejected: invalid request body")
		return
	}

	createdPrice, err := h.assetPriceService.Create(c.Request.Context(), services.CreateAssetPriceInput{
		AssetCode:      body.AssetCode,
		QuoteAssetCode: body.QuoteAssetCode,
		Price:          body.Price,
		RecordedAt:     body.RecordedAt,
	})
	if err != nil {
		log.Error(err)
		switch {
		case errors.Is(err, services.ErrInvalidAssetPrice), errors.Is(err, services.ErrInvalidAsset):
			writeBadRequest(c, err)
		case errors.Is(err, services.ErrAssetNotFound):
			writeNotFound(c, err)
		default:
			writeInternalServerError(c, err)
		}
		return
	}

	log.Info("asset price created successfully")
	encodeJSONResponse(c, http.StatusCreated, createdPrice)
}
