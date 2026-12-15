package src

import (
	"bytes"
	"encoding/json"
	"iter"
	"math/big"
	"slices"
	"strings"
)

// Document is a loaded document: a normalized, typed view of the interface it describes, & its JSON form.
type Document struct {
	// Name is the document's file name, or the name given to Parse.
	Name string
	// OpenRPC is the version of the standard the document uses.
	OpenRPC    string
	Info       Info
	Protocol   *Protocol // nil when the document has no `protocol`
	Components Components

	exports, imports []*Method
	json             []byte
	t                *tree
	schemas          map[string]*Schema
	checker          *checker
}

// Info is the document's Info Object.
type Info struct {
	Title, Version, Summary, Description string
}

// Protocol is how the component & its peer exchange messages. Framing is empty with `transport: http`.
type Protocol struct {
	Transport, Framing, Serialization string
}

// Components holds the document's reusable objects that tools need by name.
type Components struct {
	Schemas *OrderedMap[*Schema]
	Errors  *OrderedMap[*ErrorObject]
}

// ParamStructure is how a method's params are passed.
type ParamStructure string

const (
	ByName     ParamStructure = "by-name"
	ByPosition ParamStructure = "by-position"
	Either     ParamStructure = "either"
)

// Method is a method, with its references resolved & its defaults applied.
type Method struct {
	Name, Summary, Description string
	Deprecated                 bool
	// ParamStructure defaults to Either.
	ParamStructure ParamStructure
	Params         []*ContentDescriptor
	// Result is nil for a notification.
	Result *ContentDescriptor
	Errors []*ErrorObject

	pointer string
}

// Pointer is where the method is written: the Reference Object's location when it is given by reference.
func (m *Method) Pointer() string { return m.pointer }

// Notification is whether the method is a notification, ie: it has no result.
func (m *Method) Notification() bool { return m.Result == nil }

// ContentDescriptor is a param or result, with its references resolved & its defaults applied.
type ContentDescriptor struct {
	Name, Summary, Description string
	// Required defaults to false.
	Required, Deprecated bool
	Schema               *Schema

	pointer string
}

// Pointer is where the content descriptor is written: the Reference Object's location when it is given by reference.
func (c *ContentDescriptor) Pointer() string { return c.pointer }

// ErrorObject is an application error a method may return.
type ErrorObject struct {
	Code    int64
	Message string
	Data    json.RawMessage // nil when the error has no data
	// Component is the key of the error component it is, or is a reference to, eg: `InvalidWorkspace`. Empty for an
	// error written inline in a method.
	Component string

	pointer string
}

// Pointer is where the error is written: the Reference Object's location when it is given by reference.
func (e *ErrorObject) Pointer() string { return e.pointer }

// Schema is a Schema Object. It keeps the raw JSON Schema, which tools interpret themselves.
type Schema struct {
	doc       *Document
	pointer   string
	value     any
	component string
	// scoped is whether an `$id` applies to the schema, so its `$ref`s don't resolve against the document.
	scoped bool
}

// Pointer is where the schema is written in the document.
func (s *Schema) Pointer() string { return s.pointer }

// Value is the raw JSON Schema: a bool, or a map[string]any of JSON values, whose numbers are json.Number.
func (s *Schema) Value() any { return s.value }

// Component is the key of the schema component this is, eg: `Dependency`, or empty when it isn't one.
func (s *Schema) Component() string { return s.component }

// Keys are the schema's keywords in the order they are written, & nil for a boolean schema.
func (s *Schema) Keys() []string { return slices.Clone(s.doc.t.keys[s.pointer]) }

// Ref is the schema's `$ref`, if it has one.
func (s *Schema) Ref() (string, bool) {
	obj, _ := s.value.(map[string]any)
	ref, ok := obj["$ref"].(string)
	return ref, ok
}

// Resolve follows the schema's `$ref` to the schema it refers to, when that is a location in the document, eg:
// `#/components/schemas/Dependency`. It is nil when the schema has no `$ref`, or its `$ref` refers elsewhere, eg: to
// the meta-schema or through an `$id`.
func (s *Schema) Resolve() *Schema {
	ref, ok := s.Ref()
	if !ok || s.scoped {
		return nil
	}
	target, ok := refTarget(ref)
	if !ok {
		return nil
	}
	return s.doc.schemaAt(target, false)
}

// Child returns the subschema at a path of keywords, member names & item indexes below this one, eg:
// `Child("properties", "name")` or `Child("allOf", "0")`. Nil when there is no such value.
func (s *Schema) Child(path ...string) *Schema {
	pointer := s.pointer
	for _, token := range path {
		pointer = childPointer(pointer, token)
	}
	if _, ok := lookup(s.doc.t.value, pointer); !ok {
		return nil
	}
	return s.doc.schemaAt(pointer, s.scoped)
}

// schemaAt returns the one Schema for a location, so a schema compares equal to itself however it is reached.
func (d *Document) schemaAt(pointer string, scoped bool) *Schema {
	if s, ok := d.schemas[pointer]; ok {
		return s
	}
	value, ok := lookup(d.t.value, pointer)
	if !ok {
		return nil
	}
	if obj, ok := value.(map[string]any); ok {
		if _, hasID := obj["$id"]; hasID {
			scoped = true
		}
	}
	s := &Schema{doc: d, pointer: pointer, value: value, scoped: scoped}
	if key, ok := strings.CutPrefix(pointer, "/components/schemas/"); ok && !strings.Contains(key, "/") {
		s.component = pointerUnescaper.Replace(key)
	}
	d.schemas[pointer] = s
	return s
}

// Exports are the methods the component provides, whether written as `exports` or `methods`.
func (d *Document) Exports() []*Method { return slices.Clone(d.exports) }

// Imports are the methods the peer provides & the component calls. Empty when the document has none.
func (d *Document) Imports() []*Method { return slices.Clone(d.imports) }

// JSON is the document as compact JSON, equal to the document as written, with its members in the order written.
// This is what a component's `rpc.discover` returns.
func (d *Document) JSON() []byte { return slices.Clone(d.json) }

// OrderedMap is a map that keeps the order its keys are written in.
type OrderedMap[V any] struct {
	keys   []string
	values map[string]V
}

func (m *OrderedMap[V]) set(key string, value V) {
	if m.values == nil {
		m.values = map[string]V{}
	}
	if _, ok := m.values[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.values[key] = value
}

// Keys are the map's keys, in order.
func (m *OrderedMap[V]) Keys() []string {
	if m == nil {
		return nil
	}
	return slices.Clone(m.keys)
}

// Get returns the value for a key.
func (m *OrderedMap[V]) Get(key string) (V, bool) {
	if m == nil {
		var zero V
		return zero, false
	}
	v, ok := m.values[key]
	return v, ok
}

// Len is the number of keys.
func (m *OrderedMap[V]) Len() int {
	if m == nil {
		return 0
	}
	return len(m.keys)
}

// All iterates over the map's keys & values, in order.
func (m *OrderedMap[V]) All() iter.Seq2[string, V] {
	return func(yield func(string, V) bool) {
		if m == nil {
			return
		}
		for _, k := range m.keys {
			if !yield(k, m.values[k]) {
				return
			}
		}
	}
}

// newDocument builds the normalized view of a document that has passed every check.
func newDocument(t *tree, r *resolver, name string) *Document {
	d := &Document{Name: name, t: t, schemas: map[string]*Schema{}, checker: &checker{}}
	root, _ := t.value.(map[string]any)
	d.OpenRPC, _ = root["openrpc"].(string)

	info := obj(root["info"])
	d.Info = Info{
		Title: str(info, "title"), Version: str(info, "version"), Summary: str(info, "summary"),
		Description: str(info, "description"),
	}

	if p, ok := root["protocol"].(map[string]any); ok {
		d.Protocol = &Protocol{
			Transport: str(p, "transport"), Framing: str(p, "framing"),
			Serialization: str(p, "serialization"),
		}
	}

	d.Components.Schemas = &OrderedMap[*Schema]{}
	for _, key := range t.keys["/components/schemas"] {
		d.Components.Schemas.set(key, d.schemaAt(childPointer("/components/schemas", key), false))
	}
	d.Components.Errors = &OrderedMap[*ErrorObject]{}
	for _, key := range t.keys["/components/errors"] {
		pointer := childPointer("/components/errors", key)
		value, _ := lookup(t.value, pointer)
		d.Components.Errors.set(key, d.errorObject(r, pointer, value))
	}

	exportsKey := "exports"
	if _, ok := root["methods"]; ok {
		exportsKey = "methods"
	}
	d.exports = d.methods(r, exportsKey, root[exportsKey])
	d.imports = d.methods(r, "imports", root["imports"])

	var buf bytes.Buffer
	t.encodeJSON(&buf, t.value, "")
	d.json = buf.Bytes()
	return d
}

func (d *Document) methods(r *resolver, key string, value any) []*Method {
	list, _ := value.([]any)
	methods := make([]*Method, 0, len(list))
	for i, item := range list {
		at := childPointer(childPointer("", key), i)
		target, v, _ := r.follow(at, item)
		m := obj(v)
		method := &Method{
			Name: str(m, "name"), Summary: str(m, "summary"), Description: str(m, "description"),
			Deprecated: m["deprecated"] == true, ParamStructure: Either, pointer: at,
		}
		if ps, ok := m["paramStructure"].(string); ok {
			method.ParamStructure = ParamStructure(ps)
		}
		for j, p := range listOf(m["params"]) {
			method.Params = append(method.Params, d.contentDescriptor(r, childPointer(childPointer(target, "params"), j), p))
		}
		if result, ok := m["result"]; ok {
			method.Result = d.contentDescriptor(r, childPointer(target, "result"), result)
		}
		for j, e := range listOf(m["errors"]) {
			method.Errors = append(method.Errors, d.errorObject(r, childPointer(childPointer(target, "errors"), j), e))
		}
		methods = append(methods, method)
	}
	return methods
}

func (d *Document) contentDescriptor(r *resolver, at string, value any) *ContentDescriptor {
	target, v, _ := r.follow(at, value)
	cd := obj(v)
	return &ContentDescriptor{
		Name: str(cd, "name"), Summary: str(cd, "summary"), Description: str(cd, "description"),
		Required: cd["required"] == true, Deprecated: cd["deprecated"] == true,
		Schema: d.schemaAt(childPointer(target, "schema"), false), pointer: at,
	}
}

func (d *Document) errorObject(r *resolver, at string, value any) *ErrorObject {
	target, v, _ := r.follow(at, value)
	e := obj(v)
	out := &ErrorObject{Message: str(e, "message"), pointer: at}
	if key, ok := strings.CutPrefix(target, "/components/errors/"); ok && !strings.Contains(key, "/") {
		out.Component = pointerUnescaper.Replace(key)
	}
	if n, ok := e["code"].(json.Number); ok {
		if rat, ok := new(big.Rat).SetString(n.String()); ok && rat.IsInt() && rat.Num().IsInt64() {
			out.Code = rat.Num().Int64()
		}
	}
	if data, ok := e["data"]; ok {
		var buf bytes.Buffer
		d.t.encodeJSON(&buf, data, childPointer(target, "data"))
		out.Data = buf.Bytes()
	}
	return out
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func listOf(v any) []any {
	l, _ := v.([]any)
	return l
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}
