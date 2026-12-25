package docs

import (
	_ "embed"

	"go.yaml.in/yaml/v3"
)

//go:embed swagger.yaml
var rawYAML []byte

var page PageView

func init() {
	var doc Document
	if err := yaml.Unmarshal(rawYAML, &doc); err != nil {
		panic("docs: parse embedded swagger.yaml: " + err.Error())
	}
	page = buildPage(&doc)
}

// Page returns the documentation view model built from the embedded OpenAPI document.
func Page() PageView { return page }

// Raw returns the embedded OpenAPI document bytes.
func Raw() []byte { return rawYAML }
