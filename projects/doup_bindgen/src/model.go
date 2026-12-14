package src

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	doupopenrpc "github.com/brad-jones/doup-openspec/projects/doup_openrpc"
)

// TypeKind is the shape of a type in the target-neutral model.
type TypeKind int

const (
	KindString TypeKind = iota + 1
	KindInteger
	KindNumber
	KindBoolean
	KindList   // Elem is the type of its items
	KindMap    // from strings to Elem
	KindRecord // a Named's fields
	KindEnum   // a Named's string values
	KindAny    // any JSON value
	KindRaw    // a JSON value left undecoded, for a schema outside the supported subset
	KindNamed  // Named
)

// Type is a type as it is used in one place.
type Type struct {
	Kind TypeKind
	// Nullable is whether the value may be null.
	Nullable bool
	Elem     *Type
	Named    *Named
}

// Named is a named type: a schema component, a method's params, or an inline record or string enum, named after
// where it is used.
type Named struct {
	Words []string
	// Def is what the type is. Its Kind is KindRecord or KindEnum for a record or enum, else the type it stands for.
	Def *Type
	// Nullable is whether the type may be null, so every use of it is nullable.
	Nullable bool
	Fields   []*Field // a record's fields
	Values   []string // a string enum's values
	Doc      Doc
	// Pointer is where the type's schema is written.
	Pointer string
	// Component is the key of the schema component this is, if it is one.
	Component string
	// Params is the method whose params as a whole this record is, if it is one.
	Params *Method
}

// Field is a member of a record, or a param of a method.
type Field struct {
	// Name is the member's name, as in the document & on the wire.
	Name     string
	Words    []string
	Type     *Type
	Required bool
	Doc      Doc
	Pointer  string
	// Indirect is set on a required field whose type leads back to its own record through required fields, so the
	// field must be a reference for the type to be finite.
	Indirect bool
}

// Doc is the documentation of a type, field or method.
type Doc struct {
	Summary, Description string
	Deprecated           bool
}

// Method is one method of the interface, in one direction.
type Method struct {
	Name  string
	Words []string
	// TypeWords start the names of the method's inline types: its words, prefixed with `import` or `export` when the
	// same name is both imported & exported.
	TypeWords      []string
	Doc            Doc
	Notification   bool
	ParamStructure doupopenrpc.ParamStructure
	Params         []*Field
	// ParamsType is the record of the method's params as a whole, nil when it has none.
	ParamsType *Named
	// Result is nil for a notification.
	Result  *Type
	Errors  []*ErrorDecl
	Pointer string
}

// ErrorDecl is an error a method declares.
type ErrorDecl struct {
	Words   []string
	Code    int64
	Message string
	Data    json.RawMessage
	Pointer string
	// Component is the key of the error component this is, if it is one.
	Component string
}

// Warning is something the generator did that the author may want to know about, eg: falling back to raw JSON.
type Warning struct {
	Pointer string
	Message string
}

func (w Warning) String() string { return w.Pointer + ": " + w.Message }

// Model is the target-neutral model of a document's interface, from which each target emits its bindings.
type Model struct {
	Exports, Imports []*Method
	// Named are every named type, components first, in a stable order.
	Named  []*Named
	Errors []*ErrorDecl
	// Discover is whether the document exports `rpc.discover`.
	Discover bool
	// Document is the document as JSON.
	Document []byte
	Warnings []Warning
}

// schemaKeys are the keywords that change a schema's type, so a `$ref`, `allOf`, `anyOf` or `oneOf` beside them is
// outside the supported subset.
var schemaKeys = []string{
	"$ref", "type", "properties", "items", "additionalProperties", "enum", "const", "allOf", "anyOf", "oneOf",
}

// unsupportedKeys are outside the supported subset wherever they are.
var unsupportedKeys = []string{
	"if", "then", "else", "not", "patternProperties", "dependentSchemas", "prefixItems", "$dynamicRef",
}

type builder struct {
	model      *Model
	components map[string]*Named
	inline     map[string]*Type
	resolving  map[string]bool
	validField func(string) bool
}

// buildModel builds the model of a loaded document. validField says whether the target can name a record's member, as
// written in the document, eg: in a Go struct tag.
func buildModel(doc *doupopenrpc.Document, validField func(string) bool) *Model {
	b := &builder{
		model:      &Model{Document: doc.JSON()},
		components: map[string]*Named{},
		inline:     map[string]*Type{},
		resolving:  map[string]bool{},
		validField: validField,
	}

	// Every schema component is a named type, whether or not it is used.
	for _, s := range doc.Components.Schemas.All() {
		b.component(s)
	}
	for key, e := range doc.Components.Errors.All() {
		b.model.Errors = append(b.model.Errors, &ErrorDecl{
			Words: words(key), Code: e.Code, Message: e.Message,
			Data: e.Data, Pointer: e.Pointer(), Component: key,
		})
	}

	both := map[string]bool{}
	for _, m := range doc.Imports() {
		for _, e := range doc.Exports() {
			if e.Name == m.Name {
				both[m.Name] = true
			}
		}
	}
	for _, m := range doc.Exports() {
		if m.Name == "rpc.discover" {
			b.model.Discover = true
			continue
		}
		b.model.Exports = append(b.model.Exports, b.method(m, both[m.Name], "export"))
	}
	for _, m := range doc.Imports() {
		b.model.Imports = append(b.model.Imports, b.method(m, both[m.Name], "import"))
	}

	b.breakAliasCycles()
	b.markIndirectFields()
	return b.model
}

func (b *builder) method(m *doupopenrpc.Method, both bool, direction string) *Method {
	out := &Method{
		Name: m.Name, Words: words(m.Name), Notification: m.Notification(), ParamStructure: m.ParamStructure,
		Doc: Doc{Summary: m.Summary, Description: m.Description, Deprecated: m.Deprecated}, Pointer: m.Pointer(),
	}
	out.TypeWords = out.Words
	if both {
		out.TypeWords = append([]string{direction}, out.Words...)
	}
	for _, p := range m.Params {
		out.Params = append(out.Params, &Field{
			Name: p.Name, Words: words(p.Name), Required: p.Required, Pointer: p.Pointer(),
			Doc:  Doc{Summary: p.Summary, Description: p.Description, Deprecated: p.Deprecated},
			Type: b.schema(p.Schema, join(out.TypeWords, words(p.Name))),
		})
	}
	if len(out.Params) > 0 {
		out.ParamsType = &Named{
			Words: join(out.TypeWords, []string{"params"}), Def: &Type{Kind: KindRecord}, Fields: out.Params,
			Pointer: m.Pointer() + "/params", Params: out,
		}
		b.model.Named = append(b.model.Named, out.ParamsType)
	}
	if m.Result != nil {
		out.Result = b.schema(m.Result.Schema, join(out.TypeWords, []string{"result"}))
	}
	for _, e := range m.Errors {
		if e.Component != "" {
			for _, decl := range b.model.Errors {
				if decl.Component == e.Component {
					out.Errors = append(out.Errors, decl)
				}
			}
			continue
		}
		decl := &ErrorDecl{
			Words: join(out.TypeWords, codeWords(e.Code)), Code: e.Code, Message: e.Message,
			Data: e.Data, Pointer: e.Pointer(),
		}
		b.model.Errors = append(b.model.Errors, decl)
		out.Errors = append(out.Errors, decl)
	}
	return out
}

func codeWords(code int64) []string {
	if code < 0 {
		return []string{"neg" + strconv.FormatInt(-code, 10)}
	}
	return []string{strconv.FormatInt(code, 10)}
}

func join(a, b []string) []string { return append(slices.Clone(a), b...) }

func (b *builder) warn(s *doupopenrpc.Schema, format string, args ...any) *Type {
	b.model.Warnings = append(b.model.Warnings, Warning{
		Pointer: s.Pointer(),
		Message: fmt.Sprintf(format, args...) + ", so its type is raw JSON",
	})
	return &Type{Kind: KindRaw}
}

// component returns the named type of a schema component, defining it the first time.
func (b *builder) component(s *doupopenrpc.Schema) *Type {
	n, ok := b.components[s.Component()]
	if !ok {
		n = &Named{Words: words(s.Component()), Component: s.Component(), Pointer: s.Pointer(), Doc: docOf(s)}
		b.components[s.Component()] = n
		b.model.Named = append(b.model.Named, n)
		// The component is registered first, so a schema referring back to it uses its name.
		n.Def = b.shape(s, n.Words, n)
		if n.Def.Nullable {
			n.Def.Nullable, n.Nullable = false, true
		}
	}
	return &Type{Kind: KindNamed, Named: n, Nullable: n.Nullable}
}

// schema returns the type of a schema used in one place, naming any inline type it needs after name.
func (b *builder) schema(s *doupopenrpc.Schema, name []string) *Type {
	if s == nil {
		return &Type{Kind: KindAny}
	}
	if s.Component() != "" {
		return b.component(s)
	}
	if t, ok := b.inline[s.Pointer()]; ok {
		return t
	}
	t := b.shape(s, name, nil)
	b.inline[s.Pointer()] = t
	return t
}

// shape maps a schema onto the model. A record or string enum is defined as into, when given, or else as an inline
// named type, named name.
func (b *builder) shape(s *doupopenrpc.Schema, name []string, into *Named) *Type {
	obj, ok := s.Value().(map[string]any)
	if !ok {
		if s.Value() == true {
			return &Type{Kind: KindAny}
		}
		return b.warn(s, "the schema `false` allows no value")
	}
	for _, k := range unsupportedKeys {
		if _, has := obj[k]; has {
			return b.warn(s, "`%s` is outside the supported subset of JSON Schema", k)
		}
	}
	siblings := func(except string) bool {
		for _, k := range schemaKeys {
			if _, has := obj[k]; has && k != except {
				return true
			}
		}
		return false
	}

	if ref, ok := s.Ref(); ok {
		if siblings("$ref") {
			return b.warn(s, "a `$ref` beside other keywords that shape the type is outside the supported subset")
		}
		target := s.Resolve()
		if target == nil {
			return b.warn(s, "the `$ref` %q doesn't refer to a schema in the document", ref)
		}
		if target.Component() != "" {
			return b.component(target)
		}
		if b.resolving[target.Pointer()] {
			return b.warn(s, "the `$ref` %q refers back to itself", ref)
		}
		b.resolving[target.Pointer()] = true
		defer delete(b.resolving, target.Pointer())
		return b.schemaInto(target, name, into)
	}

	if all, ok := obj["allOf"].([]any); ok {
		if len(all) != 1 || siblings("allOf") {
			return b.warn(s, "`allOf` with more than one schema is outside the supported subset")
		}
		return b.schemaInto(s.Child("allOf", "0"), name, into)
	}

	for _, union := range []string{"anyOf", "oneOf"} {
		branches, ok := obj[union].([]any)
		if !ok {
			continue
		}
		if len(branches) != 2 || siblings(union) {
			return b.warn(s, "`%s` is outside the supported subset, unless it only makes a schema nullable", union)
		}
		for i := range branches {
			if isNullSchema(branches[i]) {
				t := *b.schemaInto(s.Child(union, strconv.Itoa(1-i)), name, into)
				t.Nullable = true
				return &t
			}
		}
		return b.warn(s, "`%s` is outside the supported subset, unless it only makes a schema nullable", union)
	}

	// The type: one type, optionally with null.
	var types []string
	switch t := obj["type"].(type) {
	case string:
		types = []string{t}
	case []any:
		for _, v := range t {
			if str, ok := v.(string); ok {
				types = append(types, str)
			}
		}
	}
	nullable := slices.Contains(types, "null")
	types = slices.DeleteFunc(types, func(t string) bool { return t == "null" })
	if len(types) > 1 {
		return b.warn(s, "a `type` list other than one type & null is outside the supported subset")
	}
	if nullable && len(types) == 0 {
		return b.warn(s, "a schema that only allows null is outside the supported subset")
	}
	typ := ""
	if len(types) == 1 {
		typ = types[0]
	}

	t := b.typed(s, obj, typ, name, into)
	if nullable && t.Kind != KindRaw {
		t.Nullable = true
	}
	return t
}

// schemaInto maps a subschema that stands for its parent, eg: the only member of an `allOf`, defining any record or
// enum as into.
func (b *builder) schemaInto(s *doupopenrpc.Schema, name []string, into *Named) *Type {
	if into == nil || s.Component() != "" {
		return b.schema(s, name)
	}
	return b.shape(s, name, into)
}

func isNullSchema(v any) bool {
	obj, ok := v.(map[string]any)
	return ok && obj["type"] == "null"
}

func (b *builder) typed(s *doupopenrpc.Schema, obj map[string]any, typ string, name []string, into *Named) *Type {
	if values, ok := enumValues(obj); ok {
		return b.enum(s, values, typ, name, into)
	}
	_, hasProps := obj["properties"]
	_, hasItems := obj["items"]
	_, hasAdditional := obj["additionalProperties"]
	if typ == "" {
		switch {
		case hasProps, hasAdditional:
			typ = "object"
		case hasItems:
			typ = "array"
		default:
			return &Type{Kind: KindAny}
		}
	}
	switch typ {
	case "string":
		return &Type{Kind: KindString}
	case "integer":
		return &Type{Kind: KindInteger}
	case "number":
		return &Type{Kind: KindNumber}
	case "boolean":
		return &Type{Kind: KindBoolean}
	case "array":
		items := s.Child("items")
		if items == nil || items.Value() == true {
			return &Type{Kind: KindList, Elem: &Type{Kind: KindAny}}
		}
		return &Type{Kind: KindList, Elem: b.schema(items, join(name, []string{"item"}))}
	case "object":
		additional := s.Child("additionalProperties")
		_, additionalIsSchema := obj["additionalProperties"].(map[string]any)
		if hasProps {
			if additionalIsSchema {
				return b.warn(s, "`properties` together with an `additionalProperties` schema is outside the supported "+
					"subset")
			}
			return b.record(s, obj, name, into)
		}
		if additional == nil || !additionalIsSchema {
			return &Type{Kind: KindMap, Elem: &Type{Kind: KindAny}}
		}
		return &Type{Kind: KindMap, Elem: b.schema(additional, join(name, []string{"value"}))}
	}
	return b.warn(s, "the type %q is outside the supported subset", typ)
}

// enumValues are the values an `enum` or `const` allows.
func enumValues(obj map[string]any) ([]any, bool) {
	if values, ok := obj["enum"].([]any); ok {
		return values, true
	}
	if v, ok := obj["const"]; ok {
		return []any{v}, true
	}
	return nil, false
}

func (b *builder) enum(s *doupopenrpc.Schema, values []any, typ string, name []string, into *Named) *Type {
	nullable := false
	kinds := map[string]bool{}
	var strs []string
	for _, v := range values {
		switch v := v.(type) {
		case nil:
			nullable = true
		case string:
			kinds["string"] = true
			strs = append(strs, v)
		case bool:
			kinds["boolean"] = true
		case json.Number:
			if strings.ContainsAny(v.String(), ".eE") {
				kinds["number"] = true
			} else {
				kinds["integer"] = true
			}
		default:
			kinds["structured"] = true
		}
	}
	if kinds["integer"] && kinds["number"] {
		delete(kinds, "integer")
	}
	if len(kinds) != 1 || kinds["structured"] {
		return b.warn(s, "an `enum` mixing JSON types is outside the supported subset")
	}
	var t *Type
	switch {
	case kinds["string"]:
		n := into
		if n == nil {
			n = b.newInline(s, name)
		}
		n.Values = strs
		n.Def = &Type{Kind: KindEnum}
		t = b.use(n, into)
	case kinds["integer"]:
		t = &Type{Kind: KindInteger}
	case kinds["number"]:
		t = &Type{Kind: KindNumber}
	default:
		t = &Type{Kind: KindBoolean}
	}
	t.Nullable = nullable
	return t
}

func (b *builder) record(s *doupopenrpc.Schema, obj map[string]any, name []string, into *Named) *Type {
	required := map[string]bool{}
	if list, ok := obj["required"].([]any); ok {
		for _, r := range list {
			if str, ok := r.(string); ok {
				required[str] = true
			}
		}
	}
	props := s.Child("properties")
	for _, key := range props.Keys() {
		if !b.validField(key) {
			return b.warn(s, "the property name %q can't be used as a field's name on the wire", key)
		}
	}
	n := into
	if n == nil {
		n = b.newInline(s, name)
	}
	n.Def = &Type{Kind: KindRecord}
	for _, key := range props.Keys() {
		p := props.Child(key)
		n.Fields = append(n.Fields, &Field{
			Name: key, Words: words(key), Required: required[key], Doc: docOf(p), Pointer: p.Pointer(),
			Type: b.schema(p, join(n.Words, words(key))),
		})
	}
	return b.use(n, into)
}

// newInline registers an inline named type, before it is defined, so a schema referring back to it uses its name.
func (b *builder) newInline(s *doupopenrpc.Schema, name []string) *Named {
	n := &Named{Words: slices.Clone(name), Pointer: s.Pointer(), Doc: docOf(s)}
	b.model.Named = append(b.model.Named, n)
	b.inline[s.Pointer()] = &Type{Kind: KindNamed, Named: n}
	return n
}

// use is how a record or enum defined as n is used: as its definition when it is a component's (into), else by name.
func (b *builder) use(n, into *Named) *Type {
	if n == into {
		return &Type{Kind: n.Def.Kind}
	}
	return &Type{Kind: KindNamed, Named: n}
}

func docOf(s *doupopenrpc.Schema) Doc {
	obj, _ := s.Value().(map[string]any)
	title, _ := obj["title"].(string)
	description, _ := obj["description"].(string)
	deprecated, _ := obj["deprecated"].(bool)
	return Doc{Summary: title, Description: description, Deprecated: deprecated}
}

// breakAliasCycles turns named types that only stand for each other, eg: components that are `$ref`s to each other,
// into raw JSON, as they describe no value.
func (b *builder) breakAliasCycles() {
	for _, n := range b.model.Named {
		seen := map[*Named]bool{n: true}
		for t := n.Def; t != nil && t.Kind == KindNamed; t = t.Named.Def {
			if seen[t.Named] {
				b.model.Warnings = append(b.model.Warnings, Warning{
					Pointer: n.Pointer,
					Message: "the schema only refers to schemas that refer back to it, so its type is raw JSON",
				})
				n.Def = &Type{Kind: KindRaw}
				break
			}
			seen[t.Named] = true
		}
	}
}

// markIndirectFields marks the required, non-nullable fields that lead back to their own record through other such
// fields, so the record's type is finite.
func (b *builder) markIndirectFields() {
	for _, n := range b.model.Named {
		if n.Def.Kind != KindRecord {
			continue
		}
		for _, f := range n.Fields {
			if target := direct(f); target != nil && reaches(target, n, map[*Named]bool{}) {
				f.Indirect = true
			}
		}
	}
}

// direct is the record a field holds by value, if any.
func direct(f *Field) *Named {
	if !f.Required || f.Indirect || f.Type.Nullable || f.Type.Kind != KindNamed {
		return nil
	}
	n := f.Type.Named
	for n.Def.Kind == KindNamed && !n.Def.Nullable && !n.Nullable {
		n = n.Def.Named
	}
	if n.Nullable || n.Def.Kind != KindRecord {
		return nil
	}
	return n
}

func reaches(from, to *Named, seen map[*Named]bool) bool {
	if from == to {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	for _, f := range from.Fields {
		if next := direct(f); next != nil && reaches(next, to, seen) {
			return true
		}
	}
	return false
}
