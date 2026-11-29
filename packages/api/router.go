package api

import (
	"fmt"
	"net/http"
	"time"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/gin-gonic/gin"

	"github.com/AD-Tech-Projects/Ledger/packages/handlers"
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

func NewRouter(handlers *handlers.Handlers, log logger.ContextLogger) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(requestLogger(log), recovery(log))

	router.GET("/health", healthCheckHandler)

	router.POST("/owner", handlers.Owner.Create)

	router.POST("/asset", handlers.Asset.Create)
	router.POST("/asset-price", handlers.AssetPrice.Create)

	router.POST("/account", handlers.Account.Create)

	router.GET("/wallets", handlers.Wallet.List)
	router.POST("/wallet", handlers.Wallet.Create)
	router.GET("/wallet/:id", handlers.Wallet.GetById)
	router.DELETE("/wallet/:id", handlers.Wallet.Deactivate)

	router.GET("/transactions", handlers.Transaction.List)
	router.POST("/transaction", handlers.Transaction.Create)
	router.GET("/transaction/:id", handlers.Transaction.GetById)

	return router
}

func healthCheckHandler(c *gin.Context) {
	c.String(http.StatusOK, "OK")
}
