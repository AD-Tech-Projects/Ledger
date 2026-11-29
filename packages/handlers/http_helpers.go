package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func decodeRequestBody[T any](c *gin.Context) (*T, bool) {
	var value T

	if err := c.ShouldBindJSON(&value); err != nil {
		_ = c.Error(err)
		c.String(http.StatusBadRequest, "invalid request body")
		return nil, false
	}

	return &value, true
}

func encodeJSONResponse[T any](c *gin.Context, status int, result T) {
	c.JSON(status, result)
}

func writeError(c *gin.Context, status int, err error) {
	_ = c.Error(err)
	c.String(status, err.Error())
}

// writeInternalServerError answers with a generic text: the real error (which may come from the database) is only kept in
// the gin errors, so the request logger logs it, and never reaches the client
func writeInternalServerError(c *gin.Context, err error) {
	_ = c.Error(err)
	c.String(http.StatusInternalServerError, "internal server error")
}

func writeBadRequest(c *gin.Context, err error) {
	writeError(c, http.StatusBadRequest, err)
}

func writeNotFound(c *gin.Context, err error) {
	writeError(c, http.StatusNotFound, err)
}

func writeUnprocessableEntity(c *gin.Context, err error) {
	writeError(c, http.StatusUnprocessableEntity, err)
}

func writeConflict(c *gin.Context, err error) {
	writeError(c, http.StatusConflict, err)
}
