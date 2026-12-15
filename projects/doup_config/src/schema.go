package src

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

var printer = message.NewPrinter(language.English)

// compileSchema compiles an embedded schema, panicking if it's invalid as that's a bug in this module.
func compileSchema(name string, data []byte) *jsonschema.Schema {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		panic(fmt.Sprintf("parse %s: %v", name, err))
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(name, doc); err != nil {
		panic(fmt.Sprintf("add %s: %v", name, err))
	}
	return c.MustCompile(name)
}

// validateSchema validates value against schema, returning a SchemaError that never includes the offending value.
func validateSchema(schema *jsonschema.Schema, value any) error {
	err := schema.Validate(value)
	if err == nil {
		return nil
	}
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return &SchemaError{Message: "could not be validated"}
	}
	// Descend while there is a single cause, stopping at a branch (eg: a failed oneOf), which is where the violation
	// is best described from.
	var ancestors []*jsonschema.ValidationError
	for len(invalid.Causes) == 1 {
		if _, ok := invalid.ErrorKind.(*kind.PropertyNames); ok {
			break
		}
		ancestors = append(ancestors, invalid)
		invalid = invalid.Causes[0]
	}
	if key, ok := invalid.ErrorKind.(*kind.PropertyNames); ok {
		return propertyNameError(value, invalid, key, ancestors)
	}
	pointer := joinPointer(invalid.InstanceLocation)
	// An unknown key is reported at the key, which is the config's own text & never a value.
	if unknown, ok := invalid.ErrorKind.(*kind.AdditionalProperties); ok && len(unknown.Properties) > 0 {
		pointer += "/" + escapePointer(slices.Min(unknown.Properties))
	}
	return &SchemaError{Pointer: pointer, Message: maskedMessage(invalid.ErrorKind)}
}

// propertyNameError reports a key failing `propertyNames` at the key, which is the config's own text & never a value.
// jsonschema shares the object's location with later siblings rather than copying it, so it may have been overwritten,
// though never its length. The nearest ancestor's location was copied, so it is a true prefix, & the object is the
// first one at the right depth below it that has the key.
func propertyNameError(
	value any, invalid *jsonschema.ValidationError, key *kind.PropertyNames, ancestors []*jsonschema.ValidationError,
) *SchemaError {
	var prefix []string
	if len(ancestors) > 0 {
		prefix = ancestors[len(ancestors)-1].InstanceLocation
	}
	location := prefix
	if node, ok := lookupValue(value, prefix); ok {
		if suffix, ok := findObjectWithKey(node, len(invalid.InstanceLocation)-len(prefix), key.Property); ok {
			location = append(slices.Clone(prefix), suffix...)
		}
	}
	message := maskedMessage(key)
	if len(invalid.Causes) == 1 {
		message = strings.Replace(maskedMessage(invalid.Causes[0].ErrorKind), "value", "key", 1)
	}
	return &SchemaError{Pointer: joinPointer(location) + "/" + escapePointer(key.Property), Message: message}
}

// lookupValue returns what is at path in a generic value.
func lookupValue(value any, path []string) (any, bool) {
	for _, segment := range path {
		switch node := value.(type) {
		case map[string]any:
			item, ok := node[segment]
			if !ok {
				return nil, false
			}
			value = item
		case []any:
			i, err := strconv.Atoi(segment)
			if err != nil || i < 0 || i >= len(node) {
				return nil, false
			}
			value = node[i]
		default:
			return nil, false
		}
	}
	return value, true
}

// findObjectWithKey returns the path of the first object depth levels below node that has key, in key & index order.
func findObjectWithKey(node any, depth int, key string) ([]string, bool) {
	if depth <= 0 {
		object, ok := node.(map[string]any)
		if _, has := object[key]; ok && has {
			return nil, true
		}
		return nil, false
	}
	switch node := node.(type) {
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(node)) {
			if path, ok := findObjectWithKey(node[name], depth-1, key); ok {
				return append([]string{name}, path...), true
			}
		}
	case []any:
		for i, item := range node {
			if path, ok := findObjectWithKey(item, depth-1, key); ok {
				return append([]string{strconv.Itoa(i)}, path...), true
			}
		}
	}
	return nil, false
}

// maskedMessage describes a violation in terms of what the schema wants, never what the value is.
func maskedMessage(k jsonschema.ErrorKind) string {
	switch k := k.(type) {
	case *kind.Group, *kind.Schema, *kind.Reference:
		return "value is invalid"
	case *kind.OneOf:
		if len(k.Subschemas) > 1 {
			return "value matches more than one of the allowed shapes"
		}
		return "value does not match any of the allowed shapes"
	case *kind.AnyOf:
		return "value does not match any of the allowed shapes"
	case *kind.Not:
		return "value matches a shape it must not"
	case *kind.FalseSchema:
		return "value is not allowed"
	case *kind.Type:
		return "value must be of type " + strings.Join(k.Want, " or ")
	case *kind.Enum:
		return "value is not one of the allowed values"
	case *kind.Const:
		return "value is not the allowed value"
	case *kind.Format:
		return "value is not a valid " + k.Want
	case *kind.Pattern:
		return "value does not match the pattern " + k.Want
	case *kind.MinLength:
		return fmt.Sprintf("value must be at least %d characters long", k.Want)
	case *kind.MaxLength:
		return fmt.Sprintf("value must be at most %d characters long", k.Want)
	case *kind.Minimum:
		return "value must be at least " + ratString(k.Want)
	case *kind.Maximum:
		return "value must be at most " + ratString(k.Want)
	case *kind.ExclusiveMinimum:
		return "value must be more than " + ratString(k.Want)
	case *kind.ExclusiveMaximum:
		return "value must be less than " + ratString(k.Want)
	case *kind.MultipleOf:
		return "value must be a multiple of " + ratString(k.Want)
	case *kind.MinItems:
		return fmt.Sprintf("array must have at least %d items", k.Want)
	case *kind.MaxItems:
		return fmt.Sprintf("array must have at most %d items", k.Want)
	case *kind.UniqueItems:
		return "array items must be unique"
	case *kind.MinProperties:
		return fmt.Sprintf("object must have at least %d properties", k.Want)
	case *kind.MaxProperties:
		return fmt.Sprintf("object must have at most %d properties", k.Want)
	case *kind.Required, *kind.AdditionalProperties, *kind.DependentRequired, *kind.Dependency:
		// These name properties (keys), never values, so their own messages are safe.
		return k.LocalizedString(printer)
	case *kind.PropertyNames:
		return fmt.Sprintf("property name %q is invalid", k.Property)
	}
	return fmt.Sprintf("value fails the schema's %q keyword", strings.Join(k.KeywordPath(), "/"))
}

func ratString(r *big.Rat) string {
	if r.IsInt() {
		return r.Num().String()
	}
	f, _ := r.Float64()
	return fmt.Sprint(f)
}
