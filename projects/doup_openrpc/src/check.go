package src

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// checker compiles a document's Schema Objects on first use, to check values against them.
type checker struct {
	mu       sync.Mutex
	compiler *jsonschema.Compiler
	compiled map[string]*jsonschema.Schema
}

// CheckResult checks a value against the method's result schema, returning every problem found, or nil when it
// passes. See CheckParam for the values accepted. A notification has no result, so any value gets a problem saying so.
func (m *Method) CheckResult(value any) []Problem {
	if m.Result == nil {
		return []Problem{{Message: fmt.Sprintf("the method %q is a notification, it has no result", m.Name)}}
	}
	return m.Result.Schema.check(value)
}

// CheckParam checks a value against the schema of the method's param called name, returning every problem found, or nil
// when it passes. An unknown param gets a problem saying so.
//
// The value is a decoded JSON value, made of map[string]any, []any, string, bool, nil & numbers, which may be
// json.Number (as decoded with json.Decoder.UseNumber), float64 or any other Go int or float type. A json.RawMessage
// is decoded first. Each problem's Pointer is the JSON pointer of where it is in the value, & its Line & Column are 0.
// A missing required member is reported at the object that lacks it, naming the member.
func (m *Method) CheckParam(name string, value any) []Problem {
	for _, p := range m.Params {
		if p.Name == name {
			return p.Schema.check(value)
		}
	}
	return []Problem{{Message: fmt.Sprintf("the method %q has no param %q", m.Name, name)}}
}

// CheckParams checks a call's params, as a whole, against the method's params, returning every problem found, or nil
// when they pass. params is a JSON object for params passed by name, a JSON array for params passed by position, or nil
// for none. Each param is checked as CheckParam does, & its problems are at pointers into params, eg: `/level`. Every
// required param must be given, params must be passed as the method's ParamStructure allows, & no other params may be
// given, except `_meta` in params passed by name.
func (m *Method) CheckParams(params any) []Problem {
	params, problem := decodeRaw(params)
	if problem != nil {
		return []Problem{*problem}
	}
	var out []Problem
	switch params := params.(type) {
	case nil:
		out = m.checkMissing(func(*ContentDescriptor, int) bool { return false })
	case map[string]any:
		if m.ParamStructure == ByPosition {
			return []Problem{{Message: fmt.Sprintf("the method %q takes its params by position, as an array", m.Name)}}
		}
		out = m.checkMissing(func(p *ContentDescriptor, _ int) bool {
			_, ok := params[p.Name]
			return ok
		})
		for _, name := range sortedKeys(params) {
			at := childPointer("", name)
			i := slices.IndexFunc(m.Params, func(p *ContentDescriptor) bool { return p.Name == name })
			switch {
			case i >= 0:
				out = append(out, prefixed(at, m.Params[i].Schema.check(params[name]))...)
			case name != "_meta":
				out = append(out, Problem{Pointer: at, Message: fmt.Sprintf("the method %q has no param %q", m.Name, name)})
			}
		}
	case []any:
		if m.ParamStructure == ByName {
			return []Problem{{Message: fmt.Sprintf("the method %q takes its params by name, as an object", m.Name)}}
		}
		out = m.checkMissing(func(_ *ContentDescriptor, i int) bool { return i < len(params) })
		for i, value := range params {
			at := childPointer("", i)
			if i >= len(m.Params) {
				out = append(out, Problem{Pointer: at, Message: fmt.Sprintf("the method %q has only %d param(s)",
					m.Name, len(m.Params))})
				continue
			}
			out = append(out, prefixed(at, m.Params[i].Schema.check(value))...)
		}
	default:
		return []Problem{{Message: "params must be an object, an array or null"}}
	}
	return out
}

// checkMissing reports every required param that isn't given.
func (m *Method) checkMissing(given func(*ContentDescriptor, int) bool) []Problem {
	var out []Problem
	for i, p := range m.Params {
		if p.Required && !given(p, i) {
			out = append(out, Problem{Message: fmt.Sprintf("the param %q is required", p.Name)})
		}
	}
	return out
}

func prefixed(at string, ps []Problem) []Problem {
	for i := range ps {
		ps[i].Pointer = at + ps[i].Pointer
	}
	return ps
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// decodeRaw decodes a json.RawMessage into a JSON value, with numbers as json.Number. Other values are returned as is.
func decodeRaw(value any) (any, *Problem) {
	raw, ok := value.(json.RawMessage)
	if !ok {
		return value, nil
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, &Problem{Message: fmt.Sprintf("the value is not valid JSON: %v", err)}
	}
	return v, nil
}

// check validates a value against the schema, with its `$ref`s resolved within the document.
func (s *Schema) check(value any) []Problem {
	value, problem := decodeRaw(value)
	if problem != nil {
		return []Problem{*problem}
	}
	compiled, err := s.doc.compiled(s.pointer)
	if err != nil {
		return []Problem{{Message: fmt.Sprintf("the schema at %s can't be compiled: %v", s.pointer, err)}}
	}
	err = compiled.Validate(value)
	if err == nil {
		return nil
	}
	verr, ok := err.(*jsonschema.ValidationError)
	if !ok {
		return []Problem{{Message: err.Error()}}
	}
	var out []Problem
	for _, leaf := range valueLeaves(verr, value) {
		out = append(out, valueProblems(leaf)...)
	}
	return out
}

// compiled returns the Schema Object at pointer, compiled once.
func (d *Document) compiled(pointer string) (*jsonschema.Schema, error) {
	d.checker.mu.Lock()
	defer d.checker.mu.Unlock()
	if s, ok := d.checker.compiled[pointer]; ok {
		return s, nil
	}
	if d.checker.compiler == nil {
		c, err := newDocumentCompiler(d.t.value)
		if err != nil {
			return nil, err
		}
		d.checker.compiler = c
		d.checker.compiled = map[string]*jsonschema.Schema{}
	}
	s, err := d.checker.compiler.Compile(fragmentURL(pointer))
	if err != nil {
		return nil, err
	}
	d.checker.compiled[pointer] = s
	return s, nil
}

// valueLeaves returns the errors at the leaves of a failed validation of a value. Where none of the branches of a oneOf
// or anyOf match, branches that only fail because the value is of another type are dropped, eg: the `type: null`
// branch of a nullable object, so the problems are those of the branches the value could have been meant for.
func valueLeaves(e *jsonschema.ValidationError, root any) []*jsonschema.ValidationError {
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
		kept := slices.DeleteFunc(slices.Clone(causes), func(c *jsonschema.ValidationError) bool {
			return onlyTypeMismatch(c, len(e.InstanceLocation), root)
		})
		if len(kept) > 0 {
			causes = kept
		}
	}
	var out []*jsonschema.ValidationError
	for _, c := range causes {
		out = append(out, valueLeaves(c, root)...)
	}
	return out
}

// onlyTypeMismatch is whether a branch fails only because the value at depth is of a type it doesn't allow.
func onlyTypeMismatch(e *jsonschema.ValidationError, depth int, root any) bool {
	for _, leaf := range valueLeaves(e, root) {
		if _, ok := leaf.ErrorKind.(*kind.Type); !ok || len(leaf.InstanceLocation) != depth {
			return false
		}
	}
	return true
}

// valueProblems describes a leaf error. A missing member is reported at the object that lacks it, which exists in the
// value, & an unexpected or badly named one at the member itself.
func valueProblems(e *jsonschema.ValidationError) []Problem {
	if k, ok := e.ErrorKind.(*kind.Required); ok {
		pointer := joinPointer(e.InstanceLocation)
		out := make([]Problem, 0, len(k.Missing))
		for _, name := range k.Missing {
			out = append(out, Problem{Pointer: pointer, Message: strconv.Quote(name) + " is required"})
		}
		return out
	}
	leaf := leafProblems(e)
	out := make([]Problem, 0, len(leaf))
	for _, p := range leaf {
		out = append(out, Problem{Pointer: p.pointer, Message: p.message})
	}
	return out
}
