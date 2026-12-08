package api

import "net/http"

const (
	GET     = http.MethodGet
	POST    = http.MethodPost
	PUT     = http.MethodPut
	PATCH   = http.MethodPatch
	DELETE  = http.MethodDelete
	HEAD    = http.MethodHead
	TRACE   = http.MethodTrace
	CONNECT = http.MethodConnect
)
