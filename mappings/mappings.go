// Package mappings embeds the built-in webhook mappings in the binary.
package mappings

import "embed"

//go:embed *.json
var FS embed.FS
