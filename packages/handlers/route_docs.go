package handlers

// RouteDocs documents a route in the OpenAPI specification, which is built at startup from these values and from the types
// and tags of the structs (json, path, query, format, enum, example, minimum, maximum...)
type RouteDocs struct {
	Tag         string // Tag groups the routes in the Swagger UI
	Summary     string
	Description string

	Request  any            // Request is the struct with the path, query or json (body) fields; nil when the route has no input
	HasBody  bool           // HasBody is true when the fields of Request are the JSON body
	Success  ResponseDocs   // Success is the successful response
	Failures map[int]string // Failures are the plain text error responses: description by HTTP status
}

type ResponseDocs struct {
	Status      int
	Description string
	Body        any // Body is the entity answered as JSON, a string for plain text or nil for no content
}

type idRequestPath struct {
	ID string `path:"id" format:"uuid"`
}
