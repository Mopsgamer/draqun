//go:build lite

package main

import (
	"embed"
)

//go:embed go.mod package.json
var embedFS embed.FS

const isClientEmbedded = false
