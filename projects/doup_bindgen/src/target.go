package src

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	doupopenrpc "github.com/brad-jones/doup-openspec/projects/doup_openrpc"
)

// target is a language bindings can be generated for.
type target interface {
	// protocol is the protocol values the target supports, by field: transport, framing & serialization.
	protocol() map[string][]string
	// validField is whether a record's member, named as on the wire, can be a field of the target's types.
	validField(name string) bool
	// emit renders the bindings, as files by name.
	emit(m *Model, opts emitOptions) ([]file, error)
	// files are the names of every file the target ever writes.
	files() []string
}

type file struct {
	name string
	data []byte
}

type emitOptions struct {
	pkg string
	// source is the document's path relative to the output directory, with `/` separators.
	source string
}

var targets = map[string]target{"go": goTarget{}, "typescript": tsTarget{}}

// Targets are the names of the supported targets.
func Targets() []string { return slices.Sorted(maps.Keys(targets)) }

// UnknownTargetError is returned for a target the generator doesn't support.
type UnknownTargetError struct {
	Target string
}

func (e *UnknownTargetError) Error() string {
	return fmt.Sprintf("unknown target %q, the supported targets are: %s", e.Target, strings.Join(Targets(), ", "))
}

// NoProtocolError is returned for a document without a `protocol`, which doesn't say how its two sides talk.
type NoProtocolError struct {
	Document string
}

func (e *NoProtocolError) Error() string {
	return fmt.Sprintf("the document %s must declare a protocol, as without one it doesn't say how its two sides talk",
		e.Document)
}

// UnsupportedProtocolError is returned for a document declaring a protocol value its target doesn't support.
type UnsupportedProtocolError struct {
	Target, Field, Value string
}

func (e *UnsupportedProtocolError) Error() string {
	return fmt.Sprintf("the %s target doesn't support %s: %s", e.Target, e.Field, e.Value)
}

// checkProtocol checks a document declares a protocol, & that the target supports each of its values.
func checkProtocol(doc *doupopenrpc.Document, name string, t target) error {
	p := doc.Protocol
	if p == nil {
		return &NoProtocolError{Document: doc.Name}
	}
	supported := t.protocol()
	for _, field := range []struct{ name, value string }{
		{"transport", p.Transport}, {"framing", p.Framing}, {"serialization", p.Serialization},
	} {
		if !slices.Contains(supported[field.name], field.value) {
			value := field.value
			if value == "" {
				value = "(none)"
			}
			return &UnsupportedProtocolError{Target: name, Field: field.name, Value: value}
		}
	}
	return nil
}
