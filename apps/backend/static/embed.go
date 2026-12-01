package static

import "embed"

// Files embeds static OpenAPI documentation assets into the binary so /docs and /static
// work regardless of the working directory from which diskforge is launched.
//
//go:embed openapi.html openapi.json
var Files embed.FS
