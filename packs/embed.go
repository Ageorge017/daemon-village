// Package packs embeds the default asset pack in the binary.
package packs

import "embed"

//go:embed default
var FS embed.FS
