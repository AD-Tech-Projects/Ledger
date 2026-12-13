package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"

	"github.com/gin-gonic/gin"
)

func decodeRequestBody[T any](c *gin.Context) (*T, bool) {
	var value T

	if err := c.ShouldBindJSON(&value); err != nil {
		_ = c.Error(err)
		c.String(http.StatusBadRequest, invalidBodyMessage(err))
		return nil, false
	}

	return &value, true
}

// invalidBodyMessage names the field with an invalid type or out of range (e.g. an amount larger than an int64), never its value
func invalidBodyMessage(err error) string {
	var typeError *json.UnmarshalTypeError
	if errors.As(err, &typeError) && typeError.Field != "" {
		return fmt.Sprintf("invalid request body: field %s has an invalid type or is out of range (integers are limited to %d)",
			typeError.Field, int64(math.MaxInt64))
	}
	return "invalid request body"
}

func encodeJSONResponse[T any](c *gin.Context, status int, result T) {
	c.JSON(status, result)
}

func writeError(c *gin.Context, status int, err error) {
	_ = c.Error(err)
	c.JSON(status, gin.H{"error": err.Error(), "status": status})
}

// writeInternalServerError answers with a generic text: the real error (which may come from the database) is only kept in
// the gin errors, so the request logger logs it, and never reaches the client
func writeInternalServerError(c *gin.Context, err error) {
	_ = c.Error(err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error(), "status": http.StatusInternalServerError})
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
