// Package doupopenrpc loads extended OpenRPC documents, checking them against every rule of the standard, including
// those its meta-schema can't check, & gives a normalized, typed view of the interface they describe. See README.md &
// SPEC.md.
package doupopenrpc

import "github.com/brad-jones/doup-openspec/projects/doup_openrpc/src"

// MetaSchemaID is the `$id` of the standard's meta-schema.
const MetaSchemaID = src.MetaSchemaID

// The formats a document may be written in.
const (
	YAML = src.YAML
	JSON = src.JSON
)

// The ways a method's params may be passed.
const (
	ByName     = src.ByName
	ByPosition = src.ByPosition
	Either     = src.Either
)

type (
	Format                    = src.Format
	Document                  = src.Document
	Info                      = src.Info
	Protocol                  = src.Protocol
	Components                = src.Components
	ParamStructure            = src.ParamStructure
	Method                    = src.Method
	ContentDescriptor         = src.ContentDescriptor
	ErrorObject               = src.ErrorObject
	Schema                    = src.Schema
	OrderedMap[V any]         = src.OrderedMap[V]
	Problem                   = src.Problem
	InvalidDocumentError      = src.InvalidDocumentError
	UnsupportedExtensionError = src.UnsupportedExtensionError
)

// Load reads a document from a `.json`, `.yaml` or `.yml` file & checks it against every rule of the standard. A
// document that breaks any rule gives an *InvalidDocumentError listing every problem found.
func Load(path string) (*Document, error) { return src.Load(path) }

// Parse reads a document from data, in the given format, & checks it against every rule of the standard. name names
// the document in errors, eg: its file name.
func Parse(data []byte, format Format, name string) (*Document, error) {
	return src.Parse(data, format, name)
}

// FormatOf chooses a document's format by its file extension: `.json`, `.yaml` or `.yml`.
func FormatOf(path string) (Format, error) { return src.FormatOf(path) }
