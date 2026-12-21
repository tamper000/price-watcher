package assets

import "embed"

//go:embed all:dist
var FS embed.FS

//go:embed icon.png
var Icon []byte
