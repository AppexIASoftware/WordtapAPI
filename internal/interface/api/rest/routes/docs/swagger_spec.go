package docs

import _ "embed"

//go:generate go run ../../openapi/generate

//go:embed openapi.gen.json
var SwaggerJSON string
