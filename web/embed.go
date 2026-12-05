package web

import "embed"

//go:embed templates static templates/partials/_*.html
var FS embed.FS
