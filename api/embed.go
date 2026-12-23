package api

import _ "embed"

// OpenAPISpec contains the embedded OpenAPI 3.1 YAML specification for NaviServer v3.
//
//go:embed openapi.yaml
var OpenAPISpec []byte
