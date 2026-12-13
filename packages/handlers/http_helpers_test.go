package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// # Main Flux
func TestDecodeRequestBodyAcceptsTheLargestAmount(t *testing.T) {
	body, ok, _ := decodeTestBody(`{"amount":9223372036854775807}`)

	if !ok || body.Amount != 9223372036854775807 {
		t.Fatalf("ok = %v, body = %+v", ok, body)
	}
}

// # Failures
func TestDecodeRequestBodyRejectsInvalidBodies(t *testing.T) {
	const fieldMessage = "invalid request body: field amount has an invalid type or is out of range (integers are limited to 9223372036854775807)"
	tests := []struct {
		name string
		body string
		want string
	}{
		{"amount above the limit", `{"amount":9223372036854775808}`, fieldMessage},
		{"ten ETH in wei", `{"amount":10000000000000000000}`, fieldMessage},
		{"amount with decimals", `{"amount":1.5}`, fieldMessage},
		{"amount as text", `{"amount":"secret-value"}`, fieldMessage},
		{"malformed JSON", `{"amount":`, "invalid request body"},
		{"empty body", ``, "invalid request body"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body, ok, response := decodeTestBody(test.body)

			if ok || body != nil {
				t.Fatalf("expected a rejection, got %+v", body)
			}
			if response.Code != http.StatusBadRequest || response.Body.String() != test.want {
				t.Fatalf("response = %d %q, want %d %q", response.Code, response.Body.String(), http.StatusBadRequest, test.want)
			}
		})
	}
}

// helpers
func decodeTestBody(body string) (*createTransactionRequestBody, bool, *httptest.ResponseRecorder) {
	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodPost, "/transaction", strings.NewReader(body))

	decoded, ok := decodeRequestBody[createTransactionRequestBody](context)
	return decoded, ok, response
}
