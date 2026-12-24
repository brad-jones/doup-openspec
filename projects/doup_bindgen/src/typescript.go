package src

import "regexp"

// tsTarget generates TypeScript bindings, which use the @doup/jsonrpc runtime. See ADR-0066.
type tsTarget struct{}

const tsFile = "bindings.ts"

func (tsTarget) files() []string { return []string{tsFile} }

func (tsTarget) protocol() map[string][]string {
	return map[string][]string{
		"transport":     {"stdio"},
		"framing":       {"content-length"},
		"serialization": {"json"},
	}
}

// validField is whether a member can be a property of a TypeScript interface: any name can, quoted if need be, but
// `__proto__`, which would set an object's prototype rather than a member.
func (tsTarget) validField(name string) bool { return name != "" && name != "__proto__" }

// tsIdentifier matches a name that can be written as a property without quotes.
var tsIdentifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)
