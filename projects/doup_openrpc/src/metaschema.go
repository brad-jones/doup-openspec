package src

import (
	"bytes"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/brad-jones/doup-openspec/projects/doup_openrpc/gen/metaschema"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// MetaSchemaID is the `$id` of the standard's meta-schema.
const MetaSchemaID = "https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/" +
	"doup_openrpc/spec.schema.json"

var printer = message.NewPrinter(language.English)

// metaSchemaValue is the embedded meta-schema, parsed. It is only ever read.
var metaSchemaValue = sync.OnceValue(func() any {
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(metaschema.JSON))
	if err != nil {
		panic(fmt.Sprintf("parse the embedded meta-schema: %v", err))
	}
	return v
})

// offlineLoader knows only the standard's meta-schema. The JSON Schema library knows the draft 2020-12 meta-schema
// itself, & every other URL fails, so loading never reads a file or the network.
type offlineLoader struct{}

func (offlineLoader) Load(url string) (any, error) {
	if url == MetaSchemaID {
		return metaSchemaValue(), nil
	}
	return nil, fmt.Errorf("references outside the document are not supported")
}

func newCompiler() *jsonschema.Compiler {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(offlineLoader{})
	return c
}

// metaDefs are the meta-schema's `$defs` a referenced object is checked against, by the kind of object it stands for.
var metaDefs = []string{
	"importMethod", "exportMethod", "tagObject", "contentDescriptorObject", "errorObject", "linkObject",
	"examplePairingObject", "exampleObject",
}

type metaSchemas struct {
	root *jsonschema.Schema
	defs map[string]*jsonschema.Schema
}

// compiledMeta compiles the meta-schema once, panicking if it doesn't compile as that's a bug in this module.
var compiledMeta = sync.OnceValue(func() *metaSchemas {
	c := newCompiler()
	m := &metaSchemas{root: c.MustCompile(MetaSchemaID), defs: map[string]*jsonschema.Schema{}}
	for _, def := range metaDefs {
		m.defs[def] = c.MustCompile(MetaSchemaID + "#/$defs/" + def)
	}
	return m
})

// schemaProblem is one leaf of a failed validation, at a pointer relative to the value validated.
type schemaProblem struct {
	pointer string
	message string
}

// validate validates value against schema, returning every reason it fails.
func validate(schema *jsonschema.Schema, value any) []schemaProblem {
	err := schema.Validate(value)
	if err == nil {
		return nil
	}
	verr, ok := err.(*jsonschema.ValidationError)
	if !ok {
		return []schemaProblem{{message: err.Error()}}
	}
	var out []schemaProblem
	for _, leaf := range leaves(verr, value) {
		out = append(out, leafProblems(leaf)...)
	}
	return out
}

// leaves returns the errors at the leaves of a failed validation. Where none of the branches of a oneOf or anyOf match,
// only the branches that best fit the value are kept, eg: for a method that is not a Reference Object, the method
// branch rather than the reference branch.
func leaves(e *jsonschema.ValidationError, root any) []*jsonschema.ValidationError {
	if k, ok := e.ErrorKind.(*kind.PropertyNames); ok {
		fixed := *e
		fixed.InstanceLocation = propertyNamesLocation(root, e.InstanceLocation, k.Property)
		return []*jsonschema.ValidationError{&fixed}
	}
	if len(e.Causes) == 0 {
		return []*jsonschema.ValidationError{e}
	}
	causes := e.Causes
	switch e.ErrorKind.(type) {
	case *kind.OneOf, *kind.AnyOf:
		causes = bestBranches(causes, e.InstanceLocation, root)
	}
	var out []*jsonschema.ValidationError
	for _, c := range causes {
		out = append(out, leaves(c, root)...)
	}
	return out
}

func bestBranches(causes []*jsonschema.ValidationError, at []string, root any) []*jsonschema.ValidationError {
	value, _ := lookup(root, joinPointer(at))
	if obj, ok := value.(map[string]any); ok {
		_, hasRef := obj["$ref"]
		kept := slices.DeleteFunc(slices.Clone(causes), func(c *jsonschema.ValidationError) bool {
			return isReferenceBranch(c) != hasRef
		})
		if len(kept) > 0 {
			causes = kept
		}
	}
	depth := func(c *jsonschema.ValidationError) int {
		d := 0
		for _, l := range leaves(c, root) {
			d = max(d, len(l.InstanceLocation))
		}
		return d
	}
	deepest := 0
	for _, c := range causes {
		deepest = max(deepest, depth(c))
	}
	return slices.DeleteFunc(slices.Clone(causes), func(c *jsonschema.ValidationError) bool {
		return depth(c) < deepest
	})
}

// propertyNamesLocation finds the object a propertyNames error is about. The library sets the error's
// InstanceLocation to a slice it goes on reusing, so only its length can be trusted: it is the object holding the
// property at that depth, preferring the one that shares the most of the reported location.
func propertyNamesLocation(root any, reported []string, property string) []string {
	var best []string
	bestScore := -1
	var walk func(v any, at []string)
	walk = func(v any, at []string) {
		if len(at) > len(reported) {
			return
		}
		switch v := v.(type) {
		case map[string]any:
			if _, ok := v[property]; ok && len(at) == len(reported) {
				score := 0
				for i := range at {
					if at[i] == reported[i] {
						score++
					}
				}
				if score > bestScore {
					best, bestScore = slices.Clone(at), score
				}
			}
			for _, key := range slices.Sorted(maps.Keys(v)) {
				walk(v[key], append(at, key))
			}
		case []any:
			for i, item := range v {
				walk(item, append(at, strconv.Itoa(i)))
			}
		}
	}
	walk(root, nil)
	if best == nil {
		return reported
	}
	return best
}

// isReferenceBranch is whether a branch of a oneOf is the meta-schema's Reference Object, looking only through the
// `$ref`s that lead to it, not into the branch's own keywords.
func isReferenceBranch(e *jsonschema.ValidationError) bool {
	if strings.HasSuffix(e.SchemaURL, "/$defs/referenceObject") {
		return true
	}
	if ref, ok := e.ErrorKind.(*kind.Reference); ok && strings.HasSuffix(ref.URL, "/$defs/referenceObject") {
		return true
	}
	switch e.ErrorKind.(type) {
	case *kind.Group, *kind.Schema, *kind.Reference:
		return slices.ContainsFunc(e.Causes, func(c *jsonschema.ValidationError) bool {
			return len(c.InstanceLocation) == len(e.InstanceLocation) && isReferenceBranch(c)
		})
	}
	return false
}

// leafProblems describes a leaf error. Missing, unexpected & badly named members are reported at the member itself.
func leafProblems(e *jsonschema.ValidationError) []schemaProblem {
	pointer := joinPointer(e.InstanceLocation)
	switch k := e.ErrorKind.(type) {
	case *kind.Required:
		var out []schemaProblem
		for _, name := range k.Missing {
			out = append(out, schemaProblem{childPointer(pointer, name), fmt.Sprintf("%q is required", name)})
		}
		return out
	case *kind.AdditionalProperties:
		var out []schemaProblem
		for _, name := range k.Properties {
			out = append(out, schemaProblem{childPointer(pointer, name), fmt.Sprintf("%q is not allowed here", name)})
		}
		return out
	case *kind.PropertyNames:
		msg := fmt.Sprintf("the key %q is invalid", k.Property)
		if len(e.Causes) > 0 {
			msg += ": " + e.Causes[0].ErrorKind.LocalizedString(printer)
		}
		return []schemaProblem{{childPointer(pointer, k.Property), msg}}
	case *kind.FalseSchema:
		return []schemaProblem{{pointer, "this value is not allowed here" + ruleOf(e.SchemaURL)}}
	case *kind.Not, *kind.OneOf:
		return []schemaProblem{{pointer, e.ErrorKind.LocalizedString(printer) + ruleOf(e.SchemaURL)}}
	}
	return []schemaProblem{{pointer, e.ErrorKind.LocalizedString(printer)}}
}

var specLink = regexp.MustCompile(`\s*\[Spec\]\([^)]*\)\s*$`)

// ruleOf names the rule a meta-schema keyword enforces, for keywords whose own message doesn't, eg: a failed `not`. It
// is the description of the nearest enclosing schema in the meta-schema that has one.
func ruleOf(schemaURL string) string {
	base, fragment, _ := strings.Cut(schemaURL, "#")
	if base != MetaSchemaID {
		return ""
	}
	for pointer := fragment; ; pointer = parentPointer(pointer) {
		v, _ := lookup(metaSchemaValue(), pointer)
		if obj, ok := v.(map[string]any); ok {
			if desc, ok := obj["description"].(string); ok {
				return " (" + specLink.ReplaceAllString(desc, "") + ")"
			}
		}
		if pointer == "" {
			return ""
		}
	}
}
