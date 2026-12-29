// Package web embeds the built browser files. Run "make web" to create them.
package web

import "embed"

//go:embed all:dist
var FS embed.FS
