package docs

import (
	"fmt"
	"strings"
)

type Facet struct {
	Label string
	Value string
}

type ServerView struct {
	URL         string
	Description string
	Variables   []Entry[ServerVariable]
}

type PageView struct {
	Title             string
	Version           string
	OASVersion        string
	Summary           string
	Description       string
	TermsOfService    string
	Contact           *Contact
	License           *License
	JSONSchemaDialect string
	ExternalDocs      *ExternalDocs
	Servers           []ServerView
	TagGroups         []TagGroup
	SecuritySchemes   []SecuritySchemeEntry
	Security          []SecurityRequirementView
	HasSecurity       bool
	Webhooks          []WebhookEntry
	ComponentGroups   []ComponentGroup
	OperationCount    int
	SchemaCount       int
}

type TagGroup struct {
	Name         string
	Description  string
	ExternalDocs *ExternalDocs
	Anchor       string
	Operations   []OperationView
}

type WebhookEntry struct {
	Name       string
	Anchor     string
	Operations []OperationView
}

type OperationView struct {
	Method       string
	Path         string
	Summary      string
	Description  string
	OperationID  string
	Tags         []string
	Deprecated   bool
	ExternalDocs *ExternalDocs
	Anchor       string
	Parameters   []ParameterView
	RequestBody  *RequestBodyView
	Responses    []ResponseEntry
	Security     []SecurityRequirementView
	HasSecurity  bool
	Servers      []ServerView
	Callbacks    []CallbackView
}

type SecurityRequirementView struct {
	Schemes []SecurityScopeView
}

type SecurityScopeView struct {
	Name   string
	Scopes []string
}

type ParameterView struct {
	RefName     string
	Name        string
	In          string
	Description string
	Required    bool
	Deprecated  bool
	Schema      *SchemaView
	Example     string
	Examples    []ExampleView
	Content     []MediaTypeView
	Facets      []Facet
}

type RequestBodyView struct {
	RefName     string
	Description string
	Required    bool
	Content     []MediaTypeView
}

type ResponseEntry struct {
	Status   string
	Response ResponseView
}

type ResponseView struct {
	RefName     string
	Description string
	Headers     []NamedHeader
	Content     []MediaTypeView
	Links       []NamedLink
}

type MediaTypeView struct {
	Name      string
	Schema    *SchemaView
	Example   string
	Examples  []ExampleView
	Encodings []EncodingView
}

type ExampleView struct {
	Name          string
	RefName       string
	Summary       string
	Description   string
	Value         string
	ExternalValue string
}

type EncodingView struct {
	Name        string
	ContentType string
	Headers     []NamedHeader
	Facets      []Facet
}

type HeaderView struct {
	RefName     string
	Description string
	Required    bool
	Deprecated  bool
	Schema      *SchemaView
	Example     string
	Examples    []ExampleView
	Content     []MediaTypeView
	Facets      []Facet
}

type LinkView struct {
	RefName      string
	OperationRef string
	OperationID  string
	Description  string
	Parameters   []Facet
	RequestBody  string
	Server       *ServerView
}

type CallbackView struct {
	Name    string
	Anchor  string
	Entries []CallbackEntry
}

type CallbackEntry struct {
	Expression string
	Operations []OperationView
}

type SchemaEntry struct {
	Name   string
	Anchor string
	Schema SchemaView
}

type PropertyView struct {
	Name     string
	Required bool
	Schema   SchemaView
}

type AdditionalPropertiesView struct {
	Allowed string
	Schema  *SchemaView
}

type DiscriminatorView struct {
	PropertyName string
	Mapping      []Entry[string]
}

type SchemaView struct {
	RefName              string
	RefHref              string
	Cycle                bool
	Type                 string
	Title                string
	Description          string
	Format               string
	Deprecated           bool
	ReadOnly             bool
	WriteOnly            bool
	Nullable             bool
	Required             []string
	Properties           []PropertyView
	Items                *SchemaView
	PrefixItems          []SchemaView
	AdditionalProperties *AdditionalPropertiesView
	AllOf                []SchemaView
	OneOf                []SchemaView
	AnyOf                []SchemaView
	Not                  *SchemaView
	Enum                 []string
	Const                string
	Default              string
	Example              string
	Examples             []string
	Facets               []Facet
	Discriminator        *DiscriminatorView
	XML                  *XML
	ExternalDocs         *ExternalDocs
}

type NamedHeader struct {
	Name   string
	Anchor string
	Header HeaderView
}

type NamedLink struct {
	Name   string
	Anchor string
	Link   LinkView
}

type NamedResponse struct {
	Name     string
	Anchor   string
	Response ResponseView
}

type NamedParameter struct {
	Name      string
	Anchor    string
	Parameter ParameterView
}

type NamedRequestBody struct {
	Name        string
	Anchor      string
	RequestBody RequestBodyView
}

type NamedExample struct {
	Name    string
	Anchor  string
	Example ExampleView
}

type NamedCallback struct {
	Name    string
	Anchor  string
	Entries []CallbackEntry
}

type NamedPathItem struct {
	Name       string
	Anchor     string
	Operations []OperationView
}

type SecuritySchemeView struct {
	RefName          string
	Type             string
	Description      string
	Name             string
	In               string
	Scheme           string
	BearerFormat     string
	OpenIDConnectURL string
	Flows            []OAuthFlowView
}

type OAuthFlowView struct {
	Name             string
	AuthorizationURL string
	TokenURL         string
	RefreshURL       string
	Scopes           []Entry[string]
}

type SecuritySchemeEntry struct {
	Name   string
	Anchor string
	Scheme SecuritySchemeView
}

type ComponentGroup struct {
	Title         string
	Anchor        string
	Schemas       []SchemaEntry
	Responses     []NamedResponse
	Parameters    []NamedParameter
	RequestBodies []NamedRequestBody
	Headers       []NamedHeader
	Examples      []NamedExample
	Links         []NamedLink
	Callbacks     []NamedCallback
	PathItems     []NamedPathItem
}

type builder struct {
	doc *Document
}

type operationEntry struct {
	Method string
	Op     *Operation
}

func boolp(b *bool) bool {
	return b != nil && *b
}

func facetIf(list *[]Facet, label, value string) {
	if value != "" {
		*list = append(*list, Facet{Label: label, Value: value})
	}
}

func anchor(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	res := b.String()
	for strings.Contains(res, "--") {
		res = strings.ReplaceAll(res, "--", "-")
	}
	res = strings.Trim(res, "-")
	if res == "" {
		return "section"
	}
	return res
}

func withStack(stack map[string]bool, key string) map[string]bool {
	next := make(map[string]bool, len(stack)+1)
	for k, v := range stack {
		next[k] = v
	}
	if key != "" {
		next[key] = true
	}
	return next
}

func componentRef(ref, section string) (string, bool) {
	prefix := "#/components/" + section + "/"
	if !strings.HasPrefix(ref, prefix) {
		return "", false
	}
	name := strings.TrimPrefix(ref, prefix)
	name = strings.ReplaceAll(name, "~1", "/")
	name = strings.ReplaceAll(name, "~0", "~")
	return name, true
}

func operationsOf(item *PathItem) []operationEntry {
	var out []operationEntry
	add := func(m string, op *Operation) {
		if op != nil {
			out = append(out, operationEntry{Method: m, Op: op})
		}
	}
	add("GET", item.Get)
	add("PUT", item.Put)
	add("POST", item.Post)
	add("DELETE", item.Delete)
	add("OPTIONS", item.Options)
	add("HEAD", item.Head)
	add("PATCH", item.Patch)
	add("TRACE", item.Trace)
	return out
}

func buildServer(s *Server) ServerView {
	return ServerView{URL: s.URL, Description: s.Description, Variables: s.Variables}
}

func buildPage(d *Document) PageView {
	b := &builder{doc: d}
	p := PageView{
		Title:             d.Info.Title,
		Version:           d.Info.Version,
		OASVersion:        d.OpenAPI,
		Summary:           d.Info.Summary,
		Description:       d.Info.Description,
		TermsOfService:    d.Info.TermsOfService,
		Contact:           d.Info.Contact,
		License:           d.Info.License,
		JSONSchemaDialect: d.JSONSchemaDialect,
		ExternalDocs:      d.ExternalDocs,
	}
	for i := range d.Servers {
		p.Servers = append(p.Servers, buildServer(&d.Servers[i]))
	}
	p.HasSecurity, p.Security = b.buildSecurity(d.Security)

	groups := map[string]*TagGroup{}
	var order []string
	ensure := func(name string) *TagGroup {
		if g, ok := groups[name]; ok {
			return g
		}
		g := &TagGroup{Name: name, Anchor: "tag-" + anchor(name)}
		groups[name] = g
		order = append(order, name)
		return g
	}
	for i := range d.Tags {
		g := ensure(d.Tags[i].Name)
		g.Description = d.Tags[i].Description
		g.ExternalDocs = d.Tags[i].ExternalDocs
	}
	for _, pe := range d.Paths {
		item := b.resolvePathItem(&pe.Value)
		for _, entry := range operationsOf(item) {
			tags := entry.Op.Tags
			if len(tags) == 0 {
				tags = []string{"default"}
			}
			for _, tag := range tags {
				g := ensure(tag)
				g.Operations = append(g.Operations, b.buildOperation(entry.Method, pe.Key, item, entry.Op, tag, 0))
			}
			p.OperationCount++
		}
	}
	for _, name := range order {
		if g := groups[name]; len(g.Operations) > 0 {
			p.TagGroups = append(p.TagGroups, *g)
		}
	}

	for _, we := range d.Webhooks {
		item := b.resolvePathItem(&we.Value)
		wh := WebhookEntry{Name: we.Key, Anchor: "webhook-" + anchor(we.Key)}
		for _, entry := range operationsOf(item) {
			wh.Operations = append(wh.Operations, b.buildOperation(entry.Method, we.Key, item, entry.Op, "webhook-"+we.Key, 0))
			p.OperationCount++
		}
		p.Webhooks = append(p.Webhooks, wh)
	}

	p.SecuritySchemes = b.buildSecuritySchemes()
	p.ComponentGroups = b.buildComponentGroups()
	p.SchemaCount = len(d.Components.Schemas)
	return p
}

func (b *builder) resolvePathItem(item *PathItem) *PathItem {
	if item.Ref == "" {
		return item
	}
	if name, ok := componentRef(item.Ref, "pathItems"); ok {
		if target, ok := b.doc.Components.PathItems.Get(name); ok {
			target.Ref = ""
			return &target
		}
	}
	return item
}

func (b *builder) buildSecurity(reqs []SecurityRequirements) (bool, []SecurityRequirementView) {
	if reqs == nil {
		return false, nil
	}
	out := make([]SecurityRequirementView, 0, len(reqs))
	for _, req := range reqs {
		v := SecurityRequirementView{}
		for _, e := range req {
			v.Schemes = append(v.Schemes, SecurityScopeView{Name: e.Key, Scopes: e.Value})
		}
		out = append(out, v)
	}
	return true, out
}

func (b *builder) buildOperation(method, path string, item *PathItem, op *Operation, tag string, depth int) OperationView {
	v := OperationView{
		Method:       method,
		Path:         path,
		Summary:      op.Summary,
		Description:  op.Description,
		OperationID:  op.OperationID,
		Tags:         op.Tags,
		Deprecated:   op.Deprecated,
		ExternalDocs: op.ExternalDocs,
		Anchor:       "op-" + anchor(tag+"-"+method+"-"+path),
	}

	var params []ParameterView
	index := map[string]int{}
	addParam := func(p *Parameter) {
		resolved, refName := b.resolveParameter(p)
		key := resolved.Name + "|" + resolved.In
		if key == "|" {
			key = refName
		}
		pv := b.buildParameter(resolved, refName)
		if idx, ok := index[key]; ok {
			params[idx] = pv
			return
		}
		index[key] = len(params)
		params = append(params, pv)
	}
	for i := range item.Parameters {
		addParam(&item.Parameters[i])
	}
	for i := range op.Parameters {
		addParam(&op.Parameters[i])
	}
	v.Parameters = params

	if op.RequestBody != nil {
		rv := b.buildRequestBody(op.RequestBody)
		v.RequestBody = &rv
	}
	for _, re := range op.Responses {
		v.Responses = append(v.Responses, ResponseEntry{Status: re.Key, Response: b.buildResponse(&re.Value)})
	}

	secSource := op.Security
	if secSource == nil {
		secSource = b.doc.Security
	}
	v.HasSecurity, v.Security = b.buildSecurity(secSource)

	servers := item.Servers
	if len(op.Servers) > 0 {
		servers = op.Servers
	}
	for i := range servers {
		v.Servers = append(v.Servers, buildServer(&servers[i]))
	}

	if depth < 4 {
		for _, cb := range op.Callbacks {
			v.Callbacks = append(v.Callbacks, b.buildCallback(cb.Key, cb.Value, depth))
		}
	}
	return v
}

func (b *builder) buildCallback(name string, entries OrderedMap[PathItem], depth int) CallbackView {
	cv := CallbackView{Name: name, Anchor: "callback-" + anchor(name)}
	for _, expr := range entries {
		item := expr.Value
		ce := CallbackEntry{Expression: expr.Key}
		for _, entry := range operationsOf(&item) {
			ce.Operations = append(ce.Operations, b.buildOperation(entry.Method, expr.Key, &item, entry.Op, "callback-"+name, depth+1))
		}
		cv.Entries = append(cv.Entries, ce)
	}
	return cv
}

func (b *builder) resolveParameter(p *Parameter) (*Parameter, string) {
	if p.Ref == "" {
		return p, ""
	}
	if name, ok := componentRef(p.Ref, "parameters"); ok {
		if target, ok := b.doc.Components.Parameters.Get(name); ok {
			return &target, name
		}
	}
	return p, p.Ref
}

func (b *builder) buildParameter(in *Parameter, refName string) ParameterView {
	v := ParameterView{
		RefName:     refName,
		Name:        in.Name,
		In:          in.In,
		Description: in.Description,
		Required:    in.Required,
		Deprecated:  in.Deprecated,
	}
	if in.Schema != nil {
		sv := b.buildSchema(in.Schema, map[string]bool{}, false)
		v.Schema = &sv
	}
	if in.Example != nil {
		v.Example = in.Example.JSON
	}
	v.Examples = b.buildExamples(in.Examples)
	v.Content = b.buildContent(in.Content)
	if in.Style != "" {
		v.Facets = append(v.Facets, Facet{Label: "style", Value: in.Style})
	}
	if in.Explode != nil {
		v.Facets = append(v.Facets, Facet{Label: "explode", Value: fmt.Sprint(*in.Explode)})
	}
	if in.AllowEmptyValue {
		v.Facets = append(v.Facets, Facet{Label: "allowEmptyValue", Value: "true"})
	}
	if in.AllowReserved {
		v.Facets = append(v.Facets, Facet{Label: "allowReserved", Value: "true"})
	}
	return v
}

func (b *builder) buildRequestBody(in *RequestBody) RequestBodyView {
	rb := in
	refName := ""
	if in.Ref != "" {
		if name, ok := componentRef(in.Ref, "requestBodies"); ok {
			if target, ok := b.doc.Components.RequestBodies.Get(name); ok {
				rb = &target
				refName = name
			} else {
				refName = in.Ref
				rb = &RequestBody{}
			}
		} else {
			refName = in.Ref
			rb = &RequestBody{}
		}
	}
	v := RequestBodyView{RefName: refName, Description: rb.Description, Required: rb.Required}
	if v.Description == "" && in.Description != "" {
		v.Description = in.Description
	}
	v.Content = b.buildContent(rb.Content)
	return v
}

func (b *builder) buildResponse(in *Response) ResponseView {
	rb := in
	refName := ""
	if in.Ref != "" {
		if name, ok := componentRef(in.Ref, "responses"); ok {
			if target, ok := b.doc.Components.Responses.Get(name); ok {
				rb = &target
				refName = name
			} else {
				refName = in.Ref
				rb = &Response{}
			}
		} else {
			refName = in.Ref
			rb = &Response{}
		}
	}
	v := ResponseView{RefName: refName, Description: rb.Description}
	if v.Description == "" && in.Description != "" {
		v.Description = in.Description
	}
	v.Headers = b.buildHeaders(rb.Headers)
	v.Content = b.buildContent(rb.Content)
	v.Links = b.buildLinks(rb.Links)
	return v
}

func (b *builder) buildHeaders(in OrderedMap[Header]) []NamedHeader {
	var out []NamedHeader
	for _, h := range in {
		hv := b.buildHeader(&h.Value)
		out = append(out, NamedHeader{Name: h.Key, Anchor: "header-" + anchor(h.Key), Header: hv})
	}
	return out
}

func (b *builder) buildHeader(in *Header) HeaderView {
	h := in
	refName := ""
	if in.Ref != "" {
		if name, ok := componentRef(in.Ref, "headers"); ok {
			if target, ok := b.doc.Components.Headers.Get(name); ok {
				h = &target
				refName = name
			} else {
				refName = in.Ref
				h = &Header{}
			}
		} else {
			refName = in.Ref
			h = &Header{}
		}
	}
	v := HeaderView{
		RefName:     refName,
		Description: h.Description,
		Required:    h.Required,
		Deprecated:  h.Deprecated,
	}
	if v.Description == "" && in.Description != "" {
		v.Description = in.Description
	}
	if h.Schema != nil {
		sv := b.buildSchema(h.Schema, map[string]bool{}, false)
		v.Schema = &sv
	}
	if h.Example != nil {
		v.Example = h.Example.JSON
	}
	v.Examples = b.buildExamples(h.Examples)
	v.Content = b.buildContent(h.Content)
	if h.Style != "" {
		v.Facets = append(v.Facets, Facet{Label: "style", Value: h.Style})
	}
	if h.Explode != nil {
		v.Facets = append(v.Facets, Facet{Label: "explode", Value: fmt.Sprint(*h.Explode)})
	}
	if h.AllowEmptyValue {
		v.Facets = append(v.Facets, Facet{Label: "allowEmptyValue", Value: "true"})
	}
	if h.AllowReserved {
		v.Facets = append(v.Facets, Facet{Label: "allowReserved", Value: "true"})
	}
	return v
}

func (b *builder) buildLinks(in OrderedMap[Link]) []NamedLink {
	var out []NamedLink
	for _, l := range in {
		lv := b.buildLink(&l.Value)
		out = append(out, NamedLink{Name: l.Key, Anchor: "link-" + anchor(l.Key), Link: lv})
	}
	return out
}

func (b *builder) buildLink(in *Link) LinkView {
	l := in
	refName := ""
	if in.Ref != "" {
		if name, ok := componentRef(in.Ref, "links"); ok {
			if target, ok := b.doc.Components.Links.Get(name); ok {
				l = &target
				refName = name
			} else {
				refName = in.Ref
				l = &Link{}
			}
		} else {
			refName = in.Ref
			l = &Link{}
		}
	}
	v := LinkView{
		RefName:      refName,
		OperationRef: l.OperationRef,
		OperationID:  l.OperationID,
		Description:  l.Description,
	}
	if v.Description == "" && in.Description != "" {
		v.Description = in.Description
	}
	if l.RequestBody != nil {
		v.RequestBody = l.RequestBody.JSON
	}
	for _, pe := range l.Parameters {
		v.Parameters = append(v.Parameters, Facet{Label: pe.Key, Value: pe.Value.Display})
	}
	if l.Server != nil {
		sv := buildServer(l.Server)
		v.Server = &sv
	}
	return v
}

func (b *builder) buildExamples(in OrderedMap[Example]) []ExampleView {
	var out []ExampleView
	for _, ex := range in {
		out = append(out, b.buildExample(&ex.Value, ex.Key))
	}
	return out
}

func (b *builder) buildExample(in *Example, name string) ExampleView {
	e := in
	refName := ""
	if in.Ref != "" {
		if rn, ok := componentRef(in.Ref, "examples"); ok {
			if target, ok := b.doc.Components.Examples.Get(rn); ok {
				e = &target
				refName = rn
			} else {
				refName = in.Ref
				e = &Example{}
			}
		} else {
			refName = in.Ref
			e = &Example{}
		}
	}
	v := ExampleView{
		Name:          name,
		RefName:       refName,
		Summary:       e.Summary,
		Description:   e.Description,
		ExternalValue: e.ExternalValue,
	}
	if e.Value != nil {
		v.Value = e.Value.JSON
	}
	if v.Description == "" && in.Description != "" {
		v.Description = in.Description
	}
	if v.Summary == "" && in.Summary != "" {
		v.Summary = in.Summary
	}
	return v
}

func (b *builder) buildContent(in OrderedMap[MediaType]) []MediaTypeView {
	var out []MediaTypeView
	for _, e := range in {
		mt := MediaTypeView{Name: e.Key}
		if e.Value.Schema != nil {
			sv := b.buildSchema(e.Value.Schema, map[string]bool{}, true)
			mt.Schema = &sv
		}
		if e.Value.Example != nil {
			mt.Example = e.Value.Example.JSON
		}
		mt.Examples = b.buildExamples(e.Value.Examples)
		for _, enc := range e.Value.Encoding {
			ev := EncodingView{Name: enc.Key, ContentType: enc.Value.ContentType}
			ev.Headers = b.buildHeaders(enc.Value.Headers)
			if enc.Value.Style != "" {
				ev.Facets = append(ev.Facets, Facet{Label: "style", Value: enc.Value.Style})
			}
			if enc.Value.Explode != nil {
				ev.Facets = append(ev.Facets, Facet{Label: "explode", Value: fmt.Sprint(*enc.Value.Explode)})
			}
			if enc.Value.AllowReserved {
				ev.Facets = append(ev.Facets, Facet{Label: "allowReserved", Value: "true"})
			}
			mt.Encodings = append(mt.Encodings, ev)
		}
		out = append(out, mt)
	}
	return out
}

func (b *builder) buildSchema(s *Schema, stack map[string]bool, expandRef bool) SchemaView {
	if s == nil {
		return SchemaView{}
	}
	v := SchemaView{
		Title:       s.Title,
		Description: s.Description,
		Deprecated:  boolp(s.Deprecated),
		ReadOnly:    boolp(s.ReadOnly),
		WriteOnly:   boolp(s.WriteOnly),
		Nullable:    boolp(s.Nullable),
	}
	if s.Ref != "" {
		name, ok := componentRef(s.Ref, "schemas")
		if !ok {
			v.RefName = s.Ref
			v.Type = s.Ref
			return v
		}
		v.RefName = name
		v.RefHref = "#schema-" + anchor(name)
		target, found := b.doc.Components.Schemas.Get(name)
		if !found || stack[name] {
			v.Cycle = true
			return v
		}
		next := withStack(stack, name)
		if expandRef {
			res := b.buildSchema(&target, next, true)
			if s.Description != "" {
				res.Description = s.Description
			}
			if s.Title != "" {
				res.Title = s.Title
			}
			res.RefName = name
			res.RefHref = v.RefHref
			res.Cycle = false
			return res
		}
		res := b.buildSchema(&target, next, false)
		v.Type = res.Type
		if v.Type == "" {
			v.Type = res.RefName
		}
		if v.Description == "" {
			v.Description = target.Description
		}
		return v
	}

	typParts := make([]string, 0, len(s.Type))
	typParts = append(typParts, s.Type...)
	if len(typParts) == 0 {
		if len(s.Properties) > 0 || s.AdditionalProperties != nil || len(s.AllOf) > 0 || len(s.OneOf) > 0 || len(s.AnyOf) > 0 {
			typParts = []string{"object"}
		} else if s.Items != nil || len(s.PrefixItems) > 0 {
			typParts = []string{"array"}
		}
	}
	v.Type = strings.Join(typParts, " | ")
	v.Format = s.Format

	if s.Items != nil {
		iv := b.buildSchema(s.Items, stack, false)
		v.Items = &iv
		itemType := iv.RefName
		if itemType == "" {
			itemType = iv.Type
		}
		if itemType == "" {
			itemType = "any"
		}
		base := v.Type
		if base == "" {
			base = "array"
		}
		v.Type = base + "<" + itemType + ">"
	}
	for i := range s.PrefixItems {
		pv := b.buildSchema(&s.PrefixItems[i], stack, false)
		v.PrefixItems = append(v.PrefixItems, pv)
	}
	if len(s.Properties) > 0 || len(s.Required) > 0 {
		req := make(map[string]bool, len(s.Required))
		for _, r := range s.Required {
			req[r] = true
		}
		seen := make(map[string]bool, len(s.Properties))
		for _, pe := range s.Properties {
			seen[pe.Key] = true
			pv := b.buildSchema(&pe.Value, stack, false)
			v.Properties = append(v.Properties, PropertyView{Name: pe.Key, Required: req[pe.Key], Schema: pv})
		}
		for _, r := range s.Required {
			if !seen[r] {
				v.Properties = append(v.Properties, PropertyView{Name: r, Required: true})
			}
		}
	}
	if s.AdditionalProperties != nil {
		ap := &AdditionalPropertiesView{}
		if s.AdditionalProperties.Bool != nil {
			if *s.AdditionalProperties.Bool {
				ap.Allowed = "true"
			} else {
				ap.Allowed = "false"
			}
		} else if s.AdditionalProperties.Schema != nil {
			sv := b.buildSchema(s.AdditionalProperties.Schema, stack, false)
			ap.Schema = &sv
		}
		v.AdditionalProperties = ap
	}
	for i := range s.AllOf {
		sv := b.buildSchema(&s.AllOf[i], stack, false)
		v.AllOf = append(v.AllOf, sv)
	}
	for i := range s.OneOf {
		sv := b.buildSchema(&s.OneOf[i], stack, false)
		v.OneOf = append(v.OneOf, sv)
	}
	for i := range s.AnyOf {
		sv := b.buildSchema(&s.AnyOf[i], stack, false)
		v.AnyOf = append(v.AnyOf, sv)
	}
	if s.Not != nil {
		nv := b.buildSchema(s.Not, stack, false)
		v.Not = &nv
	}
	if v.Nullable && v.Type != "" && !strings.Contains(v.Type, "null") {
		v.Type += " | null"
	}

	for _, e := range s.Enum {
		v.Enum = append(v.Enum, e.Display)
	}
	if s.Const != nil {
		v.Const = s.Const.Display
	}
	if s.Default != nil {
		v.Default = s.Default.Display
	}
	if s.Example != nil {
		v.Example = s.Example.JSON
	}
	for _, e := range s.Examples {
		v.Examples = append(v.Examples, e.JSON)
	}

	add := func(label, value string) { facetIf(&v.Facets, label, value) }
	if s.MultipleOf != nil {
		add("multipleOf", s.MultipleOf.Display)
	}
	if s.Maximum != nil {
		add("maximum", s.Maximum.Display)
	}
	if s.ExclusiveMaximum != nil {
		add("exclusiveMaximum", s.ExclusiveMaximum.Display)
	}
	if s.Minimum != nil {
		add("minimum", s.Minimum.Display)
	}
	if s.ExclusiveMinimum != nil {
		add("exclusiveMinimum", s.ExclusiveMinimum.Display)
	}
	if s.MaxLength != nil {
		add("maxLength", fmt.Sprint(*s.MaxLength))
	}
	if s.MinLength != nil {
		add("minLength", fmt.Sprint(*s.MinLength))
	}
	if s.Pattern != "" {
		add("pattern", s.Pattern)
	}
	if s.MaxItems != nil {
		add("maxItems", fmt.Sprint(*s.MaxItems))
	}
	if s.MinItems != nil {
		add("minItems", fmt.Sprint(*s.MinItems))
	}
	if s.UniqueItems != nil {
		add("uniqueItems", fmt.Sprint(*s.UniqueItems))
	}
	if s.MaxProperties != nil {
		add("maxProperties", fmt.Sprint(*s.MaxProperties))
	}
	if s.MinProperties != nil {
		add("minProperties", fmt.Sprint(*s.MinProperties))
	}
	if s.ContentEncoding != "" {
		add("contentEncoding", s.ContentEncoding)
	}
	if s.ContentMediaType != "" {
		add("contentMediaType", s.ContentMediaType)
	}
	if s.Discriminator != nil {
		v.Discriminator = &DiscriminatorView{PropertyName: s.Discriminator.PropertyName, Mapping: s.Discriminator.Mapping}
	}
	if s.XML != nil {
		v.XML = s.XML
	}
	if s.ExternalDocs != nil {
		v.ExternalDocs = s.ExternalDocs
	}
	return v
}

func (b *builder) buildSecuritySchemes() []SecuritySchemeEntry {
	var out []SecuritySchemeEntry
	for _, e := range b.doc.Components.SecuritySchemes {
		sv := b.buildSecurityScheme(&e.Value)
		out = append(out, SecuritySchemeEntry{Name: e.Key, Anchor: "security-" + anchor(e.Key), Scheme: sv})
	}
	return out
}

func (b *builder) buildSecurityScheme(in *SecurityScheme) SecuritySchemeView {
	s := in
	refName := ""
	if in.Ref != "" {
		if name, ok := componentRef(in.Ref, "securitySchemes"); ok {
			if target, ok := b.doc.Components.SecuritySchemes.Get(name); ok {
				s = &target
				refName = name
			} else {
				refName = in.Ref
				s = &SecurityScheme{}
			}
		} else {
			refName = in.Ref
			s = &SecurityScheme{}
		}
	}
	v := SecuritySchemeView{
		RefName:          refName,
		Type:             s.Type,
		Description:      s.Description,
		Name:             s.Name,
		In:               s.In,
		Scheme:           s.Scheme,
		BearerFormat:     s.BearerFormat,
		OpenIDConnectURL: s.OpenIDConnectURL,
	}
	if v.Description == "" && in.Description != "" {
		v.Description = in.Description
	}
	if s.Flows != nil {
		addFlow := func(name string, f *OAuthFlow) {
			if f == nil {
				return
			}
			v.Flows = append(v.Flows, OAuthFlowView{
				Name:             name,
				AuthorizationURL: f.AuthorizationURL,
				TokenURL:         f.TokenURL,
				RefreshURL:       f.RefreshURL,
				Scopes:           f.Scopes,
			})
		}
		addFlow("implicit", s.Flows.Implicit)
		addFlow("password", s.Flows.Password)
		addFlow("clientCredentials", s.Flows.ClientCredentials)
		addFlow("authorizationCode", s.Flows.AuthorizationCode)
	}
	return v
}

func (b *builder) buildComponentGroups() []ComponentGroup {
	c := b.doc.Components
	var groups []ComponentGroup

	if len(c.Schemas) > 0 {
		g := ComponentGroup{Title: "Schemas", Anchor: "schemas"}
		for _, se := range c.Schemas {
			sv := b.buildSchema(&se.Value, withStack(map[string]bool{}, se.Key), true)
			g.Schemas = append(g.Schemas, SchemaEntry{Name: se.Key, Anchor: "schema-" + anchor(se.Key), Schema: sv})
		}
		groups = append(groups, g)
	}
	if len(c.Responses) > 0 {
		g := ComponentGroup{Title: "Responses", Anchor: "component-responses"}
		for _, e := range c.Responses {
			g.Responses = append(g.Responses, NamedResponse{
				Name:     e.Key,
				Anchor:   "component-response-" + anchor(e.Key),
				Response: b.buildResponse(&e.Value),
			})
		}
		groups = append(groups, g)
	}
	if len(c.Parameters) > 0 {
		g := ComponentGroup{Title: "Parameters", Anchor: "component-parameters"}
		for _, e := range c.Parameters {
			resolved, refName := b.resolveParameter(&e.Value)
			g.Parameters = append(g.Parameters, NamedParameter{
				Name:      e.Key,
				Anchor:    "component-parameter-" + anchor(e.Key),
				Parameter: b.buildParameter(resolved, refName),
			})
		}
		groups = append(groups, g)
	}
	if len(c.RequestBodies) > 0 {
		g := ComponentGroup{Title: "Request Bodies", Anchor: "component-request-bodies"}
		for _, e := range c.RequestBodies {
			g.RequestBodies = append(g.RequestBodies, NamedRequestBody{
				Name:        e.Key,
				Anchor:      "component-request-body-" + anchor(e.Key),
				RequestBody: b.buildRequestBody(&e.Value),
			})
		}
		groups = append(groups, g)
	}
	if len(c.Headers) > 0 {
		g := ComponentGroup{Title: "Headers", Anchor: "component-headers"}
		for _, e := range c.Headers {
			g.Headers = append(g.Headers, NamedHeader{
				Name:   e.Key,
				Anchor: "component-header-" + anchor(e.Key),
				Header: b.buildHeader(&e.Value),
			})
		}
		groups = append(groups, g)
	}
	if len(c.Examples) > 0 {
		g := ComponentGroup{Title: "Examples", Anchor: "component-examples"}
		for _, e := range c.Examples {
			g.Examples = append(g.Examples, NamedExample{
				Name:    e.Key,
				Anchor:  "component-example-" + anchor(e.Key),
				Example: b.buildExample(&e.Value, e.Key),
			})
		}
		groups = append(groups, g)
	}
	if len(c.Links) > 0 {
		g := ComponentGroup{Title: "Links", Anchor: "component-links"}
		for _, e := range c.Links {
			g.Links = append(g.Links, NamedLink{
				Name:   e.Key,
				Anchor: "component-link-" + anchor(e.Key),
				Link:   b.buildLink(&e.Value),
			})
		}
		groups = append(groups, g)
	}
	if len(c.Callbacks) > 0 {
		g := ComponentGroup{Title: "Callbacks", Anchor: "component-callbacks"}
		for _, e := range c.Callbacks {
			cv := b.buildCallback(e.Key, e.Value, 0)
			g.Callbacks = append(g.Callbacks, NamedCallback{Name: e.Key, Anchor: cv.Anchor, Entries: cv.Entries})
		}
		groups = append(groups, g)
	}
	if len(c.PathItems) > 0 {
		g := ComponentGroup{Title: "Path Items", Anchor: "component-path-items"}
		for _, e := range c.PathItems {
			item := e.Value
			n := NamedPathItem{Name: e.Key, Anchor: "component-path-" + anchor(e.Key)}
			for _, entry := range operationsOf(&item) {
				n.Operations = append(n.Operations, b.buildOperation(entry.Method, e.Key, &item, entry.Op, "component-"+e.Key, 0))
			}
			g.PathItems = append(g.PathItems, n)
		}
		groups = append(groups, g)
	}
	return groups
}
