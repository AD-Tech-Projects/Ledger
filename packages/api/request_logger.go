package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	logger "github.com/AD-Tech-Projects/Go-Libs/packages/logger"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func requestLogger(log logger.ContextLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := uuid.NewString()
		startedAt := time.Now()
		body := limitRequestBody(c)
		request := requestLogData(c, body, requestID)

		log.Http(
			"REQUESTED - ["+c.Request.Method+"] "+c.Request.URL.Path,
			logJSON(request, log),
		)

		c.Next()

		response := map[string]any{
			"status":    c.Writer.Status(),
			"ip":        c.ClientIP(),
			"requestId": requestID,
		}
		action := "RESPONDING"
		if c.Writer.Status() >= http.StatusBadRequest || len(c.Errors) > 0 {
			action = "RESPONDING ERROR"
			if len(c.Errors) > 0 {
				response["error"] = c.Errors.Last().Error()
			}
		}

		elapsed := time.Since(startedAt).Milliseconds()
		log.Http(
			fmt.Sprintf("%s - [%s] %s (%d ms):", action, c.Request.Method, c.Request.URL.Path, elapsed),
			logJSON(response, log),
		)
	}
}

func logJSON(value any, log logger.ContextLogger) string {
	data, err := json.Marshal(value)
	if err != nil {
		log.Error("Failed to serialize HTTP log data:", err)
		return "{}"
	}
	return string(data)
}

func requestLogData(c *gin.Context, body any, requestID string) map[string]any {
	pathParams := map[string]string{}
	for _, param := range c.Params {
		pathParams[param.Key] = param.Value
	}

	queryParams := maskQueryParams(c.Request.URL.Query())

	return map[string]any{
		"pathParams":  pathParams,
		"queryParams": queryParams,
		"body":        body,
		"ip":          c.ClientIP(),
		"requestId":   requestID,
	}
}

// maxRequestBodyBytes is the largest request body accepted (1 MiB)
const maxRequestBodyBytes = 1 << 20

// limitRequestBody caps the request body before anything reads it and restores what was read, so the handlers can still
// bind it. A larger body is answered with 413 and the request is aborted.
// It returns the body in a form that is safe to log (see sanitizeBodyForLog)
func limitRequestBody(c *gin.Context) any {
	if c.Request.Body == nil {
		return map[string]any{}
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodyBytes)
	data, err := io.ReadAll(c.Request.Body)
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			c.String(http.StatusRequestEntityTooLarge, "request body too large")
			c.Abort()
			return "[omitted: body exceeds the size limit]"
		}
		return map[string]any{}
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(data))

	return sanitizeBodyForLog(data)
}
