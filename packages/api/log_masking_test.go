package api

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// # Main Flux
func TestIsSensitiveLogKeyCases(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{"uniqueIdentifier", true},
		{"document", true},
		{"accountNumber", true},
		{"iban", true},
		{"bic", true},
		{"routingCode", true},
		{"branchCode", true},
		{"cryptoAddress", true},
		{"cryptoMemo", true},
		{"password", true},
		{"secret", true},
		{"token", true},
		{"authorization", true},
		{"apiKey", true},
		{"UNIQUEIDENTIFIER", true},
		{"UniqueIdentifier", true},
		{"Document", true},
		{"IBAN", true},
		{"Authorization", true},
		{"PASSWORD", true},
		{"ApiKey", true},
		{"", false},
		{"name", false},
		{"amount", false},
		{"description", false},
		{"ownerType", false},
		{"countryCode", false},
		{"accountId", false},
		{" token", false},
		{"token ", false},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("%q", test.key), func(t *testing.T) {
			if got := isSensitiveLogKey(test.key); got != test.want {
				t.Fatalf("isSensitiveLogKey(%q) = %v, want %v", test.key, got, test.want)
			}
		})
	}
}

func TestSanitizeBodyForLogCases(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string // JSON of the sanitized body
	}{
		{"empty body", "", `{}`},
		{"blank body", " \t\r\n ", `{}`},
		{"empty object", `{}`, `{}`},
		{"empty array", `[]`, `[]`},
		{"object without sensitive fields", `{"amount":100,"description":"payment","paid":true,"fee":null}`,
			`{"amount":100,"description":"payment","fee":null,"paid":true}`},
		{"sensitive fields of an owner", `{"uniqueIdentifier":"529.982.247-25","ownerType":"INDIVIDUAL","countryCode":"BR"}`,
			`{"countryCode":"BR","ownerType":"INDIVIDUAL","uniqueIdentifier":"***"}`},
		{"sensitive fields of a bank account", `{"kind":"BANK","accountNumber":"123456-7","iban":"DE89","bic":"COBADEFF","routingCode":"021","branchCode":"0001","currency":"BRL"}`,
			`{"accountNumber":"***","bic":"***","branchCode":"***","currency":"BRL","iban":"***","kind":"BANK","routingCode":"***"}`},
		{"sensitive fields of a crypto account", `{"cryptoNetwork":"BITCOIN","cryptoAddress":"bc1q","cryptoMemo":"123"}`,
			`{"cryptoAddress":"***","cryptoMemo":"***","cryptoNetwork":"BITCOIN"}`},
		{"credentials", `{"password":"p","secret":"s","token":"t","authorization":"Bearer x","apiKey":"k"}`,
			`{"apiKey":"***","authorization":"***","password":"***","secret":"***","token":"***"}`},
		{"keys in any case", `{"UniqueIdentifier":"a","DOCUMENT":"b","Iban":"c","aPiKeY":"d"}`,
			`{"DOCUMENT":"***","Iban":"***","UniqueIdentifier":"***","aPiKeY":"***"}`},
		{"nested objects", `{"owner":{"uniqueIdentifier":"X","ownerType":"COMPANY"},"wallet":{"assetCode":"BRL","accountId":"1"}}`,
			`{"owner":{"ownerType":"COMPANY","uniqueIdentifier":"***"},"wallet":{"accountId":"1","assetCode":"BRL"}}`},
		{"deeply nested object", `{"a":{"b":{"c":{"d":{"token":"t","ok":1}}}}}`, `{"a":{"b":{"c":{"d":{"ok":1,"token":"***"}}}}}`},
		{"array of objects", `{"accounts":[{"iban":"A","name":"n1"},{"iban":"B"}]}`, `{"accounts":[{"iban":"***","name":"n1"},{"iban":"***"}]}`},
		{"top level array", `[{"token":"t"},{"amount":1}]`, `[{"token":"***"},{"amount":1}]`},
		{"array of arrays", `[[{"secret":"s"}],[1,"two",null]]`, `[[{"secret":"***"}],[1,"two",null]]`},
		{"array of scalars is kept", `{"values":[1,"two",true,null]}`, `{"values":[1,"two",true,null]}`},
		{"sensitive key with an object value", `{"document":{"number":"1","type":"CPF"}}`, `{"document":"***"}`},
		{"sensitive key with an array value", `{"secret":[1,2,3]}`, `{"secret":"***"}`},
		{"sensitive key with a number value", `{"token":123}`, `{"token":"***"}`},
		{"sensitive key with a null value", `{"password":null}`, `{"password":"***"}`},
		{"sensitive key with a boolean value", `{"iban":false}`, `{"iban":"***"}`},
		{"sensitive key with an empty value", `{"password":""}`, `{"password":"***"}`},
		{"duplicated sensitive key", `{"token":"a","token":"b"}`, `{"token":"***"}`},
		{"body with surrounding whitespace", " \n{\"token\":\"t\"}\n ", `{"token":"***"}`},
		{"scalar string body", `"just a text"`, `"just a text"`},
		{"scalar number body", `42`, `42`},
		{"null body", `null`, `null`},
		{"unicode content", `{"description":"descrição 日本語 🙂","token":"tókén"}`, `{"description":"descrição 日本語 🙂","token":"***"}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := []byte(test.body)
			original := append([]byte(nil), data...)

			got := sanitizeBodyForLog(data)

			assertJSON(t, got, test.want)
			if string(data) != string(original) {
				t.Fatalf("the received body changed: got %q, want %q", data, original)
			}
		})
	}
}

func TestSanitizeBodyForLogBodySizeBoundary(t *testing.T) {
	// {"a":"<padding>"} with the size of the body fixed by the padding
	bodyOfSize := func(size int) string { return `{"a":"` + strings.Repeat("x", size-8) + `"}` }

	tests := []struct {
		name        string
		body        string
		wantOmitted bool
	}{
		{"body at the limit is logged", bodyOfSize(maxLoggedBodyBytes), false},
		{"body below the limit is logged", bodyOfSize(maxLoggedBodyBytes - 1), false},
		{"body one byte above the limit is omitted", bodyOfSize(maxLoggedBodyBytes + 1), true},
		{"large body with a secret is omitted", `{"password":"` + strings.Repeat("s", maxLoggedBodyBytes) + `"}`, true},
		{"large body that is not JSON is omitted", strings.Repeat("a", maxLoggedBodyBytes+10), true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := sanitizeBodyForLog([]byte(test.body))

			if test.wantOmitted {
				text, ok := got.(string)
				if !ok || !strings.HasPrefix(text, "[omitted: body with ") || !strings.Contains(text, fmt.Sprint(len(test.body))) {
					t.Fatalf("sanitized body = %#v, want an omission notice with the size %d", got, len(test.body))
				}
				if strings.Contains(text, "ssss") || strings.Contains(text, "aaaa") {
					t.Fatalf("the omission notice leaks the body: %q", text)
				}
				return
			}
			object, ok := got.(map[string]any)
			if !ok || len(object["a"].(string)) != len(test.body)-8 {
				t.Fatalf("sanitized body = %#v, want the decoded object", got)
			}
		})
	}
}

func TestSanitizeBodyForLogWhitespaceBodyAboveLimitIsEmpty(t *testing.T) {
	got := sanitizeBodyForLog([]byte(strings.Repeat(" ", maxLoggedBodyBytes+1)))

	assertJSON(t, got, `{}`)
}

func TestMaskSensitiveFieldsCases(t *testing.T) {
	tests := []struct {
		name  string
		value func() any
		want  any
	}{
		{"nil value", func() any { return nil }, nil},
		{"string", func() any { return "text" }, "text"},
		{"number", func() any { return float64(10) }, float64(10)},
		{"boolean", func() any { return true }, true},
		{"empty object", func() any { return map[string]any{} }, map[string]any{}},
		{"empty array", func() any { return []any{} }, []any{}},
		{"object with sensitive and regular fields", func() any {
			return map[string]any{"token": "t", "name": "n", "nested": []any{map[string]any{"iban": "i", "id": float64(1)}}}
		}, map[string]any{"token": "***", "name": "n", "nested": []any{map[string]any{"iban": "***", "id": float64(1)}}}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := test.value()

			got := maskSensitiveFields(value)

			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("maskSensitiveFields = %#v, want %#v", got, test.want)
			}
			if !reflect.DeepEqual(value, test.value()) {
				t.Fatalf("the received value changed: got %#v, want %#v", value, test.value())
			}
		})
	}
}

func TestMaskSensitiveFieldsReturnsACopy(t *testing.T) {
	value := map[string]any{"list": []any{map[string]any{"name": "n"}}, "nested": map[string]any{"name": "n"}}

	masked := maskSensitiveFields(value).(map[string]any)
	masked["added"] = "x"
	masked["nested"].(map[string]any)["name"] = "changed"
	masked["list"].([]any)[0].(map[string]any)["name"] = "changed"

	want := map[string]any{"list": []any{map[string]any{"name": "n"}}, "nested": map[string]any{"name": "n"}}
	if !reflect.DeepEqual(value, want) {
		t.Fatalf("changing the masked copy changed the original: got %#v, want %#v", value, want)
	}
}

func TestMaskQueryParamsCases(t *testing.T) {
	tests := []struct {
		name  string
		query url.Values
		want  map[string]any
	}{
		{"nil query", nil, map[string]any{}},
		{"empty query", url.Values{}, map[string]any{}},
		{"single values", url.Values{"limit": {"10"}, "status": {"ACTIVE"}}, map[string]any{"limit": "10", "status": "ACTIVE"}},
		{"empty value", url.Values{"filter": {""}}, map[string]any{"filter": ""}},
		{"repeated parameter keeps every value", url.Values{"type": {"DEPOSIT", "TRANSFER"}}, map[string]any{"type": []string{"DEPOSIT", "TRANSFER"}}},
		{"parameter without values", url.Values{"flag": {}}, map[string]any{"flag": []string{}}},
		{"sensitive parameter", url.Values{"document": {"52998224725"}, "limit": {"10"}}, map[string]any{"document": "***", "limit": "10"}},
		{"sensitive parameter in any case", url.Values{"Token": {"t"}, "IBAN": {"i"}, "UniqueIdentifier": {"u"}},
			map[string]any{"Token": "***", "IBAN": "***", "UniqueIdentifier": "***"}},
		{"repeated sensitive parameter is masked as a single value", url.Values{"token": {"a", "b"}}, map[string]any{"token": "***"}},
		{"sensitive parameter without values", url.Values{"secret": {}}, map[string]any{"secret": "***"}},
		{"sensitive parameter with an empty value", url.Values{"password": {""}}, map[string]any{"password": "***"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			original := cloneQuery(test.query)

			got := maskQueryParams(test.query)

			if got == nil || !reflect.DeepEqual(got, test.want) {
				t.Fatalf("maskQueryParams = %#v, want %#v", got, test.want)
			}
			if !reflect.DeepEqual(test.query, original) {
				t.Fatalf("the received query changed: got %#v, want %#v", test.query, original)
			}
		})
	}
}

// # Failures
func TestSanitizeBodyForLogOmitsInvalidJSON(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"plain text", "password=secret123"},
		{"truncated object", `{"password":"secret123"`},
		{"missing quotes", `{password:secret123}`},
		{"trailing comma", `{"password":"secret123",}`},
		{"two objects", `{"password":"secret123"}{"token":"t"}`},
		{"single quotes", `{'password':'secret123'}`},
		{"invalid UTF-8", "{\"password\":\"secret\xff123\"}x"},
		{"binary data", "\x00\x01\x02secret123"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := []byte(test.body)
			original := append([]byte(nil), data...)

			got := sanitizeBodyForLog(data)

			if got != "[omitted: body is not valid JSON]" {
				t.Fatalf("sanitized body = %#v, want the invalid JSON notice", got)
			}
			if strings.Contains(fmt.Sprint(got), "secret123") {
				t.Fatalf("the notice leaks the body: %v", got)
			}
			if string(data) != string(original) {
				t.Fatalf("the received body changed: got %q, want %q", data, original)
			}
		})
	}
}

func TestSanitizeBodyForLogNilBodyIsEmpty(t *testing.T) {
	assertJSON(t, sanitizeBodyForLog(nil), `{}`)
}

// helpers
func assertJSON(t *testing.T, got any, want string) {
	t.Helper()
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("the sanitized body cannot be serialized: %v", err)
	}
	if string(data) != want {
		t.Fatalf("sanitized body = %s, want %s", data, want)
	}
}

func cloneQuery(query url.Values) url.Values {
	if query == nil {
		return nil
	}
	clone := make(url.Values, len(query))
	for key, values := range query {
		clone[key] = slices.Clone(values)
	}
	return clone
}
