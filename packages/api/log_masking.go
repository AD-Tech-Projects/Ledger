package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const (
	maskedValue = "***"
	// maxLoggedBodyBytes is the largest request body written to the logs; larger ones are omitted
	maxLoggedBodyBytes = 64 * 1024
)

// sensitiveLogKeys are the lower-case names of the fields (of JSON bodies and of query parameters) whose values are
// personal, banking or secret data and must never be logged
var sensitiveLogKeys = map[string]bool{
	"uniqueidentifier": true,
	"document":         true,
	"accountnumber":    true,
	"iban":             true,
	"bic":              true,
	"routingcode":      true,
	"branchcode":       true,
	"cryptoaddress":    true,
	"cryptomemo":       true,
	"password":         true,
	"secret":           true,
	"token":            true,
	"authorization":    true,
	"apikey":           true,
}

func isSensitiveLogKey(key string) bool {
	return sensitiveLogKeys[strings.ToLower(key)]
}

// sanitizeBodyForLog returns the request body in a form that is safe to log: JSON bodies with the sensitive fields masked at
// any depth, and a placeholder for empty, large or non-JSON bodies, which are never logged raw
func sanitizeBodyForLog(data []byte) any {
	if len(bytes.TrimSpace(data)) == 0 {
		return map[string]any{}
	}
	if len(data) > maxLoggedBodyBytes {
		return fmt.Sprintf("[omitted: body with %d bytes is too large to log]", len(data))
	}

	var body any
	if err := json.Unmarshal(data, &body); err != nil {
		return "[omitted: body is not valid JSON]"
	}
	return maskSensitiveFields(body)
}

// maskSensitiveFields returns a copy of the decoded JSON value with the values of the sensitive keys replaced by maskedValue,
// at any depth of objects and arrays; the received value is not changed
func maskSensitiveFields(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		masked := make(map[string]any, len(typed))
		for key, item := range typed {
			if isSensitiveLogKey(key) {
				masked[key] = maskedValue
				continue
			}
			masked[key] = maskSensitiveFields(item)
		}
		return masked
	case []any:
		masked := make([]any, len(typed))
		for index, item := range typed {
			masked[index] = maskSensitiveFields(item)
		}
		return masked
	default:
		return value
	}
}

// maskQueryParams returns the query parameters for the logs, with the values of the sensitive names masked
func maskQueryParams(query url.Values) map[string]any {
	params := map[string]any{}
	for key, values := range query {
		if isSensitiveLogKey(key) {
			params[key] = maskedValue
			continue
		}
		if len(values) == 1 {
			params[key] = values[0]
			continue
		}
		params[key] = values
	}
	return params
}
