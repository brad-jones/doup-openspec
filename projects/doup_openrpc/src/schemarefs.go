package src

import (
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// documentURL is the URL the document is known by while its Schema Objects are compiled. It only needs to be absolute
// & distinct from any real URL.
const documentURL = "https://openrpc.invalid/document.json"

// schemaKeywords are the draft 2020-12 keywords whose value is a schema, an array of schemas or a map of schemas.
var (
	schemaKeywords = []string{
		"additionalProperties",
		"propertyNames",
		"items",
		"contains",
		"not",
		"if",
		"then",
		"else",
		"unevaluatedItems",
		"unevaluatedProperties",
		"contentSchema",
	}
	schemaMapKeywords = []string{"properties", "patternProperties", "$defs", "definitions", "dependentSchemas"}
	schemaArrKeywords = []string{"allOf", "anyOf", "oneOf", "prefixItems"}
)

// refSite is a `$ref` (or `$dynamicRef`) in a Schema Object.
type refSite struct {
	pointer string // of the `$ref` member
	ref     string // as written
	abs     string // resolved against the schema's base URI
}

// checkSchemaRefs checks every `$ref` in every Schema Object resolves, as JSON Schema defines, without fetching
// anything. The document, without its root `$schema`, is compiled as a JSON Schema resource, which gives `$id`,
// `$anchor` & `$ref` their exact meaning, & each Schema Object in it is compiled. A `$ref` that fails is reported at
// the `$ref`.
func checkSchemaRefs(r *resolver) {
	c, err := newDocumentCompiler(r.t.value)
	if err != nil {
		return
	}

	// Every Schema Object: those of the params & results found by checkRules, & the schema & content descriptor
	// components.
	locations := slices.Clone(r.schemas)
	for _, key := range r.t.keys["/components/schemas"] {
		locations = append(locations, childPointer("/components/schemas", key))
	}
	for _, key := range r.t.keys["/components/contentDescriptors"] {
		locations = append(locations, childPointer(childPointer("/components/contentDescriptors", key), "schema"))
	}
	seen := map[string]bool{}
	for _, loc := range locations {
		if seen[loc] {
			continue
		}
		seen[loc] = true
		value, ok := lookup(r.t.value, loc)
		if !ok {
			continue
		}
		if _, isObj := value.(map[string]any); !isObj {
			continue
		}
		base, _ := url.Parse(documentURL)
		var sites []refSite
		collectRefs(value, loc, base, &sites)

		// Each `$ref` is checked on its own, by compiling what it refers to, so every broken one is reported, & only
		// once, at itself rather than at every `$ref` leading to it.
		failed := false
		for _, site := range sites {
			if _, err := c.Compile(site.abs); err != nil {
				if failing, reason := failedURL(err); failing != "" && sameResource(failing, site.abs) {
					r.ps.add(site.pointer, "the reference %q does not resolve: %s", site.ref, reason)
					failed = true
				}
			}
		}
		// A schema the meta-schema already found problems in can't be read.
		if failed || r.ps.hasProblemUnder(loc) {
			continue
		}
		if _, err := c.Compile(fragmentURL(loc)); err != nil {
			r.ps.add(loc, "the schema can't be compiled: %v", err)
		}
	}
}

// newDocumentCompiler returns a compiler that knows the document, without its root `$schema`, as a JSON Schema
// resource at documentURL, so each of its Schema Objects compiles at fragmentURL(pointer).
func newDocumentCompiler(value any) (*jsonschema.Compiler, error) {
	root, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("the document is not an object")
	}
	doc := maps.Clone(root)
	delete(doc, "$schema") // It names the meta-schema, not a dialect.
	c := newCompiler()
	if err := c.AddResource(documentURL, doc); err != nil {
		return nil, err
	}
	return c, nil
}

// collectRefs walks a schema's subschemas, collecting every `$ref` with its absolute URL. base is the schema's base
// URI, changed by any `$id`.
func collectRefs(value any, pointer string, base *url.URL, sites *[]refSite) {
	obj, ok := value.(map[string]any)
	if !ok {
		return
	}
	if id, ok := obj["$id"].(string); ok {
		if u, err := base.Parse(id); err == nil {
			base = u
		}
	}
	for _, keyword := range []string{"$ref", "$dynamicRef"} {
		ref, ok := obj[keyword].(string)
		if !ok {
			continue
		}
		abs := ref
		if u, err := base.Parse(ref); err == nil {
			abs = u.String()
		}
		*sites = append(*sites, refSite{pointer: childPointer(pointer, keyword), ref: ref, abs: abs})
	}
	for _, k := range schemaKeywords {
		if v, ok := obj[k]; ok {
			collectRefs(v, childPointer(pointer, k), base, sites)
		}
	}
	for _, k := range schemaMapKeywords {
		if m, ok := obj[k].(map[string]any); ok {
			for _, name := range slices.Sorted(maps.Keys(m)) {
				collectRefs(m[name], childPointer(childPointer(pointer, k), name), base, sites)
			}
		}
	}
	for _, k := range schemaArrKeywords {
		if a, ok := obj[k].([]any); ok {
			for i, v := range a {
				collectRefs(v, childPointer(childPointer(pointer, k), i), base, sites)
			}
		}
	}
}

// failedURL returns the URL a compile error is about, & why it failed.
func failedURL(err error) (string, string) {
	if e, ok := errors.AsType[*jsonschema.LoadURLError](err); ok {
		return e.URL, "references outside the document are not supported"
	}
	if e, ok := errors.AsType[*jsonschema.JSONPointerNotFoundError](err); ok {
		return e.URL, "there is nothing at that location"
	}
	if e, ok := errors.AsType[*jsonschema.InvalidJsonPointerError](err); ok {
		return e.URL, "it is not a valid JSON pointer"
	}
	if e, ok := errors.AsType[*jsonschema.AnchorNotFoundError](err); ok {
		return e.Reference, "there is no such anchor"
	}
	if e, ok := errors.AsType[*jsonschema.ParseURLError](err); ok {
		return e.URL, "it is not a valid URL"
	}
	return "", ""
}

// sameResource is whether a failing URL is the one a `$ref` refers to, or the resource that holds it.
func sameResource(failing, abs string) bool {
	norm := func(s string) string { return strings.TrimSuffix(s, "#") }
	if norm(failing) == norm(abs) {
		return true
	}
	doc, _, _ := strings.Cut(abs, "#")
	return norm(failing) == doc
}

func fragmentURL(pointer string) string {
	u, _ := url.Parse(documentURL)
	u.Fragment = pointer
	return u.String()
}
