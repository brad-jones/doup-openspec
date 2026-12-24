// Package doupbindgen generates bindings for both sides of an interface from an extended OpenRPC document, so neither
// side hand-writes its JSON-RPC plumbing. See README.md.
package doupbindgen

import "github.com/brad-jones/doup-openspec/projects/doup_bindgen/src"

type (
	Options                  = src.Options
	Result                   = src.Result
	Warning                  = src.Warning
	UnknownTargetError       = src.UnknownTargetError
	NoProtocolError          = src.NoProtocolError
	UnsupportedProtocolError = src.UnsupportedProtocolError
	CollisionError           = src.CollisionError
	// PackageNameError is a package name given for a target other than go.
	PackageNameError = src.PackageNameError
)

// Generate writes the bindings of a document for a target into a directory. It writes nothing unless it succeeds, &
// then only writes its own, fixed, set of files, leaving any other file there alone.
func Generate(opts Options) (Result, error) { return src.Generate(opts) }

// Targets are the names of the supported targets.
func Targets() []string { return src.Targets() }
