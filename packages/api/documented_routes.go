package api

import (
	"github.com/gin-gonic/gin"

	"github.com/AD-Tech-Projects/Ledger/packages/handlers"
)

type documentedRoute struct {
	method string
	path   string
	docs   handlers.RouteDocs
}

// documentedRoutes registers the routes together with their documentation, so no route can be registered without it
type documentedRoutes struct {
	router     *gin.Engine
	documented []documentedRoute
}

func newDocumentedRoutes(router *gin.Engine) *documentedRoutes {
	return &documentedRoutes{router: router}
}

func (r *documentedRoutes) handle(method string, path string, handler gin.HandlerFunc, docs handlers.RouteDocs) {
	r.router.Handle(method, path, handler)
	r.documented = append(r.documented, documentedRoute{method: method, path: path, docs: docs})
}
