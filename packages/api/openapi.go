package api

import (
	"fmt"
	"net/http"
	"reflect"
	"regexp"

	"github.com/swaggest/jsonschema-go"
	"github.com/swaggest/openapi-go"
	"github.com/swaggest/openapi-go/openapi31"

	"github.com/AD-Tech-Projects/Ledger/packages/domain"
)

const (
	openAPITitle       = "Ledger API"
	openAPIVersion     = "1.0"
	openAPIDescription = "Financial system built around a double-entry bookkeeping ledger.\n\n" +
		"Successful responses are the JSON of the domain entities, with PascalCase fields. Error responses are plain text. " +
		"Monetary amounts are integers in the smallest unit of the asset (10000 = BRL 100.00). " +
		"The API has no authentication yet."
)

var routeParameter = regexp.MustCompile(`:(\w+)`)

// openAPIEnums are the values of the domain enumerations, since Go types do not carry their constants
// NOTE - domain.AssetCode is not listed because any registered code is accepted
var openAPIEnums = map[reflect.Type][]any{
	reflect.TypeFor[domain.CountryCode]():       {domain.COUNTRY_US, domain.COUNTRY_BR, domain.COUNTRY_EU, domain.COUNTRY_UNKNOWN},
	reflect.TypeFor[domain.OwnerType]():         {domain.OWNER_INDIVIDUAL, domain.OWNER_COMPANY},
	reflect.TypeFor[domain.AccountKind]():       {domain.ACCOUNT_BANK, domain.ACCOUNT_CRYPTO},
	reflect.TypeFor[domain.AssetType]():         {domain.ASSET_FIAT, domain.ASSET_CRYPTO, domain.ASSET_UNBACKED},
	reflect.TypeFor[domain.AssetStatus]():       {domain.ASSET_ACTIVE, domain.ASSET_INACTIVE},
	reflect.TypeFor[domain.WalletStatus]():      {domain.WALLET_ACTIVE, domain.WALLET_INACTIVE},
	reflect.TypeFor[domain.TransactionStatus](): {domain.TRANSACTION_PENDING, domain.TRANSACTION_COMPLETED, domain.TRANSACTION_FAILED},
	reflect.TypeFor[domain.WalletType](): {
		domain.WALLET_CHECKING_CUSTODY, domain.WALLET_CHECKING_EXTERNAL, domain.WALLET_SAVINGS,
		domain.WALLET_INVESTMENT, domain.WALLET_CRYPTO_CUSTODY, domain.WALLET_CRYPTO_EXTERNAL,
	},
	reflect.TypeFor[domain.TransactionType](): {
		domain.TRANSACTION_DEPOSIT, domain.TRANSACTION_WITHDRAWAL, domain.TRANSACTION_TRANSFER, domain.TRANSACTION_REVERSAL,
		domain.TRANSACTION_YIELD, domain.TRANSACTION_FEE, domain.TRANSACTION_PURCHASE, domain.TRANSACTION_SALE,
		domain.TRANSACTION_RESERVE, domain.TRANSACTION_RELEASE, domain.TRANSACTION_HOLD, domain.TRANSACTION_UNHOLD,
	},
	reflect.TypeFor[domain.AccountIdentifierType](): {
		domain.ACCOUNT_IDENTIFIER_PERSONAL_CODE, domain.ACCOUNT_IDENTIFIER_CORPORATE_CODE, domain.ACCOUNT_IDENTIFIER_RANDOM,
		domain.ACCOUNT_IDENTIFIER_PHONE, domain.ACCOUNT_IDENTIFIER_EMAIL,
	},
	reflect.TypeFor[domain.AccountIdentifierNetwork](): {
		domain.ACCOUNT_IDENTIFIER_NETWORK_BR_PIX, domain.ACCOUNT_IDENTIFIER_NETWORK_EU_SEPA,
		domain.ACCOUNT_IDENTIFIER_NETWORK_US_WIRE, domain.ACCOUNT_IDENTIFIER_NETWORK_UNKNOWN,
	},
}

// buildOpenAPI builds the OpenAPI 3.1 specification (JSON) of the routes by reflection over their documentation and types
func buildOpenAPI(routes []documentedRoute) ([]byte, error) {
	reflector := openapi31.NewReflector()
	reflector.Spec.SetTitle(openAPITitle)
	reflector.Spec.SetVersion(openAPIVersion)
	reflector.Spec.SetDescription(openAPIDescription)
	reflector.DefaultOptions = append(reflector.DefaultOptions,
		// NOTE - the domain entities have no json tags, so their fields are serialized by the field name
		jsonschema.ProcessWithoutTags,
		jsonschema.StripDefinitionNamePrefix("Domain", "Handlers"),
		jsonschema.InterceptSchema(addEnumValues),
	)

	for _, route := range routes {
		if err := addOperation(reflector, route); err != nil {
			return nil, fmt.Errorf("%s %s: %w", route.method, route.path, err)
		}
	}

	return reflector.Spec.MarshalJSON()
}

func addOperation(reflector *openapi31.Reflector, route documentedRoute) error {
	operation, err := reflector.NewOperationContext(route.method, routeParameter.ReplaceAllString(route.path, "{$1}"))
	if err != nil {
		return err
	}

	docs := route.docs
	operation.SetTags(docs.Tag)
	operation.SetSummary(docs.Summary)
	operation.SetDescription(docs.Description)
	if docs.Request != nil {
		operation.AddReqStructure(docs.Request, openapi.WithCustomize(requireBody))
	}

	success := []openapi.ContentOption{openapi.WithHTTPStatus(docs.Success.Status), withDescription(docs.Success.Description)}
	if _, isText := docs.Success.Body.(string); isText {
		success = append(success, openapi.WithContentType("text/plain"))
	}
	operation.AddRespStructure(docs.Success.Body, success...)

	for status, description := range routeFailures(route) {
		operation.AddRespStructure("", openapi.WithHTTPStatus(status), openapi.WithContentType("text/plain"), withDescription(description))
	}

	return reflector.AddOperation(operation)
}

// routeFailures adds to the documented failures the ones common to the routes: 413 when there is a body, and 500
func routeFailures(route documentedRoute) map[int]string {
	failures := make(map[int]string, len(route.docs.Failures)+2)
	for status, description := range route.docs.Failures {
		failures[status] = description
	}
	if route.docs.HasBody {
		failures[http.StatusRequestEntityTooLarge] = "Request body larger than 1 MiB"
	}
	if len(route.docs.Failures) > 0 {
		failures[http.StatusInternalServerError] = "Internal server error"
	}
	return failures
}

func requireBody(content openapi.ContentOrReference) {
	body, isBody := content.(*openapi31.RequestBodyOrReference)
	if isBody && body.RequestBody != nil {
		body.RequestBody.WithRequired(true)
	}
}

func withDescription(description string) openapi.ContentOption {
	return func(content *openapi.ContentUnit) { content.Description = description }
}

func addEnumValues(params jsonschema.InterceptSchemaParams) (bool, error) {
	valueType := params.Value.Type()
	for valueType.Kind() == reflect.Pointer {
		valueType = valueType.Elem()
	}
	if values, isEnum := openAPIEnums[valueType]; params.Processed && isEnum {
		params.Schema.WithEnum(values...)
	}
	return false, nil
}
