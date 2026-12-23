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

	routes.handle(GET, "/health", healthCheckHandler, HealthCheckDocs)

	routes.handle(POST, "/owner", routeHandlers.Owner.Create, hdlrs.CreateOwnerDocs)

	routes.handle(POST, "/asset", routeHandlers.Asset.Create, hdlrs.CreateAssetDocs)
	routes.handle(POST, "/asset-price", routeHandlers.AssetPrice.Create, hdlrs.CreateAssetPriceDocs)

	routes.handle(POST, "/account", routeHandlers.Account.Create, hdlrs.CreateAccountDocs)

	routes.handle(GET, "/wallets", routeHandlers.Wallet.List, hdlrs.ListWalletsDocs)
	routes.handle(POST, "/wallet", routeHandlers.Wallet.Create, hdlrs.CreateWalletDocs)
	routes.handle(GET, "/wallet/:id", routeHandlers.Wallet.GetById, hdlrs.GetWalletDocs)
	routes.handle(DELETE, "/wallet/:id", routeHandlers.Wallet.Deactivate, hdlrs.DeactivateWalletDocs)
	routes.handle(PATCH, "/wallet/:id/reactivate", routeHandlers.Wallet.Activate, hdlrs.ActivateWalletDocs)

	routes.handle(GET, "/transactions", routeHandlers.Transaction.List, hdlrs.ListTransactionsDocs)
	routes.handle(POST, "/transaction", routeHandlers.Transaction.Create, hdlrs.CreateTransactionDocs)
	routes.handle(GET, "/transaction/:id", routeHandlers.Transaction.GetById, hdlrs.GetTransactionDocs)

	if isSwaggerEnabled {
		if err := registerSwagger(router, routes.documented); err != nil {
			log.Error("Failed to build the OpenAPI specification:", err)
		} else {
			log.Info("Swagger UI available at " + swaggerPath)
		}
	}

	return router
}

var HealthCheckDocs = hdlrs.RouteDocs{
	Tag:     "Health",
	Summary: "Health check",
	Success: hdlrs.ResponseDocs{Status: http.StatusOK, Description: "OK", Body: ""},
}

func healthCheckHandler(c *gin.Context) {
	c.String(http.StatusOK, "OK")
}
