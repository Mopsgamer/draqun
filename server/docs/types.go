package docs

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Entry is one ordered key/value pair from a YAML mapping.
type Entry[T any] struct {
	Key   string
	Value T
}

// OrderedMap preserves the YAML key order when decoding into Go.
type OrderedMap[T any] []Entry[T]

func (m *OrderedMap[T]) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		return nil
	}
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("expected mapping, got kind %d", node.Kind)
	}
	res := make(OrderedMap[T], 0, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		var item T
		if err := node.Content[i+1].Decode(&item); err != nil {
			return fmt.Errorf("key %q: %w", node.Content[i].Value, err)
		}
		res = append(res, Entry[T]{Key: node.Content[i].Value, Value: item})
	}
	*m = res
	return nil
}

func (m OrderedMap[T]) Get(key string) (T, bool) {
	for _, e := range m {
		if e.Key == key {
			return e.Value, true
		}
	}
	var zero T
	return zero, false
}

// Value is an arbitrary YAML value kept as pretty JSON plus a display form.
type Value struct {
	JSON    string
	Display string
}

func (v *Value) UnmarshalYAML(node *yaml.Node) error {
	v.JSON = nodeJSON(node, 0)
	if node.Kind == yaml.ScalarNode && (node.Tag == "!!str" || node.Tag == "") {
		v.Display = node.Value
	} else {
		v.Display = v.JSON
	}
	return nil
}

func nodeJSON(node *yaml.Node, depth int) string {
	indent := func(n int) string { return "\n" + strings.Repeat("  ", n) }
	switch node.Kind {
	case yaml.DocumentNode:
		if len(node.Content) > 0 {
			return nodeJSON(node.Content[0], depth)
		}
		return "null"
	case yaml.AliasNode:
		if node.Alias != nil {
			return nodeJSON(node.Alias, depth)
		}
		return "null"
	case yaml.MappingNode:
		if len(node.Content) == 0 {
			return "{}"
		}
		var b strings.Builder
		b.WriteString("{")
		for i := 0; i+1 < len(node.Content); i += 2 {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(indent(depth + 1))
			key, _ := json.Marshal(node.Content[i].Value)
			b.Write(key)
			b.WriteString(": ")
			b.WriteString(nodeJSON(node.Content[i+1], depth+1))
		}
		b.WriteString(indent(depth) + "}")
		return b.String()
	case yaml.SequenceNode:
		if len(node.Content) == 0 {
			return "[]"
		}
		var b strings.Builder
		b.WriteString("[")
		for i, c := range node.Content {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(indent(depth + 1))
			b.WriteString(nodeJSON(c, depth+1))
		}
		b.WriteString(indent(depth) + "]")
		return b.String()
	default:
		if node.Tag == "!!null" {
			return "null"
		}
		switch node.Tag {
		case "!!bool":
			if node.Value == "true" {
				return "true"
			}
			return "false"
		case "!!int", "!!float":
			if _, err := strconv.ParseFloat(node.Value, 64); err == nil {
				return node.Value
			}
		}
		b, _ := json.Marshal(node.Value)
		return string(b)
	}
}

// StringOrList decodes OpenAPI 3.1 type values (string or list).
type StringOrList []string

func (s *StringOrList) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			return nil
		}
		*s = StringOrList{node.Value}
		return nil
	case yaml.SequenceNode:
		out := make([]string, 0, len(node.Content))
		for _, c := range node.Content {
			out = append(out, c.Value)
		}
		*s = out
		return nil
	}
	return fmt.Errorf("expected string or list of strings")
}

// SchemaOrBool decodes additionalProperties values.
type SchemaOrBool struct {
	Bool   *bool
	Schema *Schema
}

func (s *SchemaOrBool) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!bool" {
		b := node.Value == "true"
		s.Bool = &b
		return nil
	}
	var sch Schema
	if err := node.Decode(&sch); err != nil {
		return err
	}
	s.Schema = &sch
	return nil
}

type Document struct {
	OpenAPI           string                 `yaml:"openapi"`
	Info              Info                   `yaml:"info"`
	JSONSchemaDialect string                 `yaml:"jsonSchemaDialect"`
	Servers           []Server               `yaml:"servers"`
	Tags              []Tag                  `yaml:"tags"`
	Paths             OrderedMap[PathItem]   `yaml:"paths"`
	Webhooks          OrderedMap[PathItem]   `yaml:"webhooks"`
	Components        Components             `yaml:"components"`
	Security          []SecurityRequirements `yaml:"security"`
	ExternalDocs      *ExternalDocs          `yaml:"externalDocs"`
}

type SecurityRequirements = OrderedMap[[]string]

type Info struct {
	Title          string   `yaml:"title"`
	Summary        string   `yaml:"summary"`
	Description    string   `yaml:"description"`
	TermsOfService string   `yaml:"termsOfService"`
	Contact        *Contact `yaml:"contact"`
	License        *License `yaml:"license"`
	Version        string   `yaml:"version"`
}

type Contact struct {
	Name  string `yaml:"name"`
	URL   string `yaml:"url"`
	Email string `yaml:"email"`
}

type License struct {
	Name       string `yaml:"name"`
	Identifier string `yaml:"identifier"`
	URL        string `yaml:"url"`
}

type Server struct {
	URL         string                     `yaml:"url"`
	Description string                     `yaml:"description"`
	Variables   OrderedMap[ServerVariable] `yaml:"variables"`
}

type ServerVariable struct {
	Enum        []string `yaml:"enum"`
	Default     string   `yaml:"default"`
	Description string   `yaml:"description"`
}

type Tag struct {
	Name         string        `yaml:"name"`
	Description  string        `yaml:"description"`
	ExternalDocs *ExternalDocs `yaml:"externalDocs"`
}

type ExternalDocs struct {
	Description string `yaml:"description"`
	URL         string `yaml:"url"`
}

type PathItem struct {
	Ref         string      `yaml:"$ref"`
	Summary     string      `yaml:"summary"`
	Description string      `yaml:"description"`
	Get         *Operation  `yaml:"get"`
	Put         *Operation  `yaml:"put"`
	Post        *Operation  `yaml:"post"`
	Delete      *Operation  `yaml:"delete"`
	Options     *Operation  `yaml:"options"`
	Head        *Operation  `yaml:"head"`
	Patch       *Operation  `yaml:"patch"`
	Trace       *Operation  `yaml:"trace"`
	Servers     []Server    `yaml:"servers"`
	Parameters  []Parameter `yaml:"parameters"`
}

type Operation struct {
	Tags         []string                         `yaml:"tags"`
	Summary      string                           `yaml:"summary"`
	Description  string                           `yaml:"description"`
	ExternalDocs *ExternalDocs                    `yaml:"externalDocs"`
	OperationID  string                           `yaml:"operationId"`
	Parameters   []Parameter                      `yaml:"parameters"`
	RequestBody  *RequestBody                     `yaml:"requestBody"`
	Responses    OrderedMap[Response]             `yaml:"responses"`
	Callbacks    OrderedMap[OrderedMap[PathItem]] `yaml:"callbacks"`
	Deprecated   bool                             `yaml:"deprecated"`
	Security     []SecurityRequirements           `yaml:"security"`
	Servers      []Server                         `yaml:"servers"`
}

type Parameter struct {
	Ref             string                `yaml:"$ref"`
	Name            string                `yaml:"name"`
	In              string                `yaml:"in"`
	Description     string                `yaml:"description"`
	Required        bool                  `yaml:"required"`
	Deprecated      bool                  `yaml:"deprecated"`
	AllowEmptyValue bool                  `yaml:"allowEmptyValue"`
	Style           string                `yaml:"style"`
	Explode         *bool                 `yaml:"explode"`
	AllowReserved   bool                  `yaml:"allowReserved"`
	Schema          *Schema               `yaml:"schema"`
	Example         *Value                `yaml:"example"`
	Examples        OrderedMap[Example]   `yaml:"examples"`
	Content         OrderedMap[MediaType] `yaml:"content"`
}

type RequestBody struct {
	Ref         string                `yaml:"$ref"`
	Description string                `yaml:"description"`
	Content     OrderedMap[MediaType] `yaml:"content"`
	Required    bool                  `yaml:"required"`
}

type Response struct {
	Ref         string                `yaml:"$ref"`
	Description string                `yaml:"description"`
	Headers     OrderedMap[Header]    `yaml:"headers"`
	Content     OrderedMap[MediaType] `yaml:"content"`
	Links       OrderedMap[Link]      `yaml:"links"`
}

type MediaType struct {
	Schema   *Schema              `yaml:"schema"`
	Example  *Value               `yaml:"example"`
	Examples OrderedMap[Example]  `yaml:"examples"`
	Encoding OrderedMap[Encoding] `yaml:"encoding"`
}

type Example struct {
	Ref           string `yaml:"$ref"`
	Summary       string `yaml:"summary"`
	Description   string `yaml:"description"`
	Value         *Value `yaml:"value"`
	ExternalValue string `yaml:"externalValue"`
}

type Encoding struct {
	ContentType   string             `yaml:"contentType"`
	Headers       OrderedMap[Header] `yaml:"headers"`
	Style         string             `yaml:"style"`
	Explode       *bool              `yaml:"explode"`
	AllowReserved bool               `yaml:"allowReserved"`
}

type Header struct {
	Ref             string                `yaml:"$ref"`
	Description     string                `yaml:"description"`
	Required        bool                  `yaml:"required"`
	Deprecated      bool                  `yaml:"deprecated"`
	AllowEmptyValue bool                  `yaml:"allowEmptyValue"`
	Style           string                `yaml:"style"`
	Explode         *bool                 `yaml:"explode"`
	AllowReserved   bool                  `yaml:"allowReserved"`
	Schema          *Schema               `yaml:"schema"`
	Example         *Value                `yaml:"example"`
	Examples        OrderedMap[Example]   `yaml:"examples"`
	Content         OrderedMap[MediaType] `yaml:"content"`
}

type Link struct {
	Ref          string            `yaml:"$ref"`
	OperationRef string            `yaml:"operationRef"`
	OperationID  string            `yaml:"operationId"`
	Parameters   OrderedMap[Value] `yaml:"parameters"`
	RequestBody  *Value            `yaml:"requestBody"`
	Description  string            `yaml:"description"`
	Server       *Server           `yaml:"server"`
}

type Schema struct {
	Ref                  string             `yaml:"$ref"`
	Title                string             `yaml:"title"`
	Description          string             `yaml:"description"`
	Type                 StringOrList       `yaml:"type"`
	Format               string             `yaml:"format"`
	Nullable             *bool              `yaml:"nullable"`
	Deprecated           *bool              `yaml:"deprecated"`
	ReadOnly             *bool              `yaml:"readOnly"`
	WriteOnly            *bool              `yaml:"writeOnly"`
	Required             []string           `yaml:"required"`
	Properties           OrderedMap[Schema] `yaml:"properties"`
	Items                *Schema            `yaml:"items"`
	PrefixItems          []Schema           `yaml:"prefixItems"`
	AdditionalProperties *SchemaOrBool      `yaml:"additionalProperties"`
	AllOf                []Schema           `yaml:"allOf"`
	OneOf                []Schema           `yaml:"oneOf"`
	AnyOf                []Schema           `yaml:"anyOf"`
	Not                  *Schema            `yaml:"not"`
	Enum                 []Value            `yaml:"enum"`
	Const                *Value             `yaml:"const"`
	Default              *Value             `yaml:"default"`
	Example              *Value             `yaml:"example"`
	Examples             []Value            `yaml:"examples"`
	MultipleOf           *Value             `yaml:"multipleOf"`
	Maximum              *Value             `yaml:"maximum"`
	ExclusiveMaximum     *Value             `yaml:"exclusiveMaximum"`
	Minimum              *Value             `yaml:"minimum"`
	ExclusiveMinimum     *Value             `yaml:"exclusiveMinimum"`
	MaxLength            *int64             `yaml:"maxLength"`
	MinLength            *int64             `yaml:"minLength"`
	Pattern              string             `yaml:"pattern"`
	MaxItems             *int64             `yaml:"maxItems"`
	MinItems             *int64             `yaml:"minItems"`
	UniqueItems          *bool              `yaml:"uniqueItems"`
	MaxProperties        *int64             `yaml:"maxProperties"`
	MinProperties        *int64             `yaml:"minProperties"`
	ContentEncoding      string             `yaml:"contentEncoding"`
	ContentMediaType     string             `yaml:"contentMediaType"`
	Discriminator        *Discriminator     `yaml:"discriminator"`
	XML                  *XML               `yaml:"xml"`
	ExternalDocs         *ExternalDocs      `yaml:"externalDocs"`
}

type Discriminator struct {
	PropertyName string             `yaml:"propertyName"`
	Mapping      OrderedMap[string] `yaml:"mapping"`
}

type XML struct {
	Name      string `yaml:"name"`
	Namespace string `yaml:"namespace"`
	Prefix    string `yaml:"prefix"`
	Attribute bool   `yaml:"attribute"`
	Wrapped   bool   `yaml:"wrapped"`
}

type Components struct {
	Schemas         OrderedMap[Schema]               `yaml:"schemas"`
	Responses       OrderedMap[Response]             `yaml:"responses"`
	Parameters      OrderedMap[Parameter]            `yaml:"parameters"`
	Examples        OrderedMap[Example]              `yaml:"examples"`
	RequestBodies   OrderedMap[RequestBody]          `yaml:"requestBodies"`
	Headers         OrderedMap[Header]               `yaml:"headers"`
	SecuritySchemes OrderedMap[SecurityScheme]       `yaml:"securitySchemes"`
	Links           OrderedMap[Link]                 `yaml:"links"`
	Callbacks       OrderedMap[OrderedMap[PathItem]] `yaml:"callbacks"`
	PathItems       OrderedMap[PathItem]             `yaml:"pathItems"`
}

type SecurityScheme struct {
	Ref              string      `yaml:"$ref"`
	Type             string      `yaml:"type"`
	Description      string      `yaml:"description"`
	Name             string      `yaml:"name"`
	In               string      `yaml:"in"`
	Scheme           string      `yaml:"scheme"`
	BearerFormat     string      `yaml:"bearerFormat"`
	Flows            *OAuthFlows `yaml:"flows"`
	OpenIDConnectURL string      `yaml:"openIdConnectUrl"`
}

type OAuthFlows struct {
	Implicit          *OAuthFlow `yaml:"implicit"`
	Password          *OAuthFlow `yaml:"password"`
	ClientCredentials *OAuthFlow `yaml:"clientCredentials"`
	AuthorizationCode *OAuthFlow `yaml:"authorizationCode"`
}

type OAuthFlow struct {
	AuthorizationURL string             `yaml:"authorizationUrl"`
	TokenURL         string             `yaml:"tokenUrl"`
	RefreshURL       string             `yaml:"refreshUrl"`
	Scopes           OrderedMap[string] `yaml:"scopes"`
}
