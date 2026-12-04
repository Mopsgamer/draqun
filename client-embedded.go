//go:build !lite

package main

import (
	"embed"
)

//go:embed go.mod package.json dist/static client/templates
var embedFS embed.FS

const isClientEmbedded = true
