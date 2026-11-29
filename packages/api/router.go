package api

import (
	"fmt"
	"net/http"
	"time"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/gin-gonic/gin"

	hdlrs "github.com/AD-Tech-Projects/Ledger/packages/handlers"
)

func Listen(port string, router *gin.Engine, log logger.ContextLogger) {
	log.Info("Starting the application on port: " + port)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	if err := server.ListenAndServe(); err != nil {
		log.Error("Server failed to start:", err)
		panic(err)
	}
}

// recovery logs the panics of the handlers and answers them with 500
func recovery(log logger.ContextLogger) gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		err := fmt.Errorf("panic recovered: %v", recovered)
		log.Error(err)
		_ = c.Error(err)
		c.AbortWithStatus(http.StatusInternalServerError)
	})
}

// NewRouter registers the routes, all of them documented. The Swagger UI and the OpenAPI specification are only exposed when
// isSwaggerEnabled is true
func NewRouter(routeHandlers *hdlrs.Handlers, log logger.ContextLogger, isSwaggerEnabled bool) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(requestLogger(log), recovery(log))

	routes := newDocumentedRoutes(router)

	routes.handle(http.MethodGet, "/health", healthCheckHandler, healthCheckDocs)

	routes.handle(http.MethodPost, "/owner", routeHandlers.Owner.Create, hdlrs.CreateOwnerDocs)

	routes.handle(http.MethodPost, "/asset", routeHandlers.Asset.Create, hdlrs.CreateAssetDocs)
	routes.handle(http.MethodPost, "/asset-price", routeHandlers.AssetPrice.Create, hdlrs.CreateAssetPriceDocs)

	routes.handle(http.MethodPost, "/account", routeHandlers.Account.Create, hdlrs.CreateAccountDocs)

	routes.handle(http.MethodGet, "/wallets", routeHandlers.Wallet.List, hdlrs.ListWalletsDocs)
	routes.handle(http.MethodPost, "/wallet", routeHandlers.Wallet.Create, hdlrs.CreateWalletDocs)
	routes.handle(http.MethodGet, "/wallet/:id", routeHandlers.Wallet.GetById, hdlrs.GetWalletDocs)
	routes.handle(http.MethodDelete, "/wallet/:id", routeHandlers.Wallet.Deactivate, hdlrs.DeactivateWalletDocs)

	routes.handle(http.MethodGet, "/transactions", routeHandlers.Transaction.List, hdlrs.ListTransactionsDocs)
	routes.handle(http.MethodPost, "/transaction", routeHandlers.Transaction.Create, hdlrs.CreateTransactionDocs)
	routes.handle(http.MethodGet, "/transaction/:id", routeHandlers.Transaction.GetById, hdlrs.GetTransactionDocs)

	if isSwaggerEnabled {
		if err := registerSwagger(router, routes.documented); err != nil {
			log.Error("Failed to build the OpenAPI specification:", err)
		} else {
			log.Info("Swagger UI available at " + swaggerPath)
		}
	}

	return router
}

var healthCheckDocs = hdlrs.RouteDocs{
	Tag:     "Health",
	Summary: "Health check",
	Success: hdlrs.ResponseDocs{Status: http.StatusOK, Description: "OK", Body: ""},
}

func healthCheckHandler(c *gin.Context) {
	c.String(http.StatusOK, "OK")
}
