package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/swaggest/swgui/v5emb"
)

const (
	swaggerPath         = "/docs"
	swaggerDocumentPath = swaggerPath + ".json"
)

// registerSwagger builds the OpenAPI specification of the routes and exposes it with the Swagger UI
func registerSwagger(router *gin.Engine, routes []documentedRoute) error {
	document, err := buildOpenAPI(routes)
	if err != nil {
		return err
	}

	userInterface := v5emb.New(openAPITitle, swaggerDocumentPath, swaggerPath)
	router.GET(swaggerDocumentPath, func(c *gin.Context) {
		c.Data(http.StatusOK, gin.MIMEJSON, document)
	})
	router.GET(swaggerPath, gin.WrapH(userInterface))
	router.GET(swaggerPath+"/*any", gin.WrapH(userInterface)) // static files of the interface

	return nil
}
