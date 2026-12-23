// Package doupplugin defines doup's plugin interfaces, ecosystem, platform & notes, each an extended OpenRPC document,
// &
// re-exports their Go bindings together with a small SDK for writing plugins in Go. A plugin depends on this module,
// doup_jsonrpc & jsonrpc2 only, never on the host. See README.md.
//
// The bindings of the documents declare the same names, so entry points & the types more than one document declares
// carry their role as a prefix, eg: EcosystemExports, PlatformHostLogParams & NotesReleaseNote. A type only one
// document declares keeps its name, eg: Dependency & PullRequest. The plugin errors are declared once, as every
// document shares their codes.
package doupplugin

import (
	"io"
	"log/slog"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/ecosystem"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/notes"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/platform"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/src"
)

// The ecosystem interface, described by ecosystem.openrpc.yaml.
type (
	// EcosystemExports are the methods an ecosystem plugin implements & the host calls.
	EcosystemExports = ecosystem.Exports
	// EcosystemImports are the methods the host implements & an ecosystem plugin calls.
	EcosystemImports = ecosystem.Imports
	// EcosystemExportsClient calls an ecosystem plugin's methods, from the host.
	EcosystemExportsClient = ecosystem.ExportsClient

	Dependency            = ecosystem.Dependency
	Occurrence            = ecosystem.Occurrence
	Versions              = ecosystem.Versions
	ReleaseSource         = ecosystem.ReleaseSource
	RunRequest            = ecosystem.RunRequest
	RunOutput             = ecosystem.RunOutput
	RunInvalidRequestData = ecosystem.RunInvalidRequestData
	RunFailedData         = ecosystem.RunFailedData
	RunExitedData         = ecosystem.RunExitedData
	LookupVersionsParams  = ecosystem.LookupVersionsParams
	ResolveSourcesParams  = ecosystem.ResolveSourcesParams
	ApplyUpdatesParams    = ecosystem.ApplyUpdatesParams
	HostRunParams         = ecosystem.HostRunParams

	EcosystemReleaseNote             = ecosystem.ReleaseNote
	EcosystemFetchReleaseNotesParams = ecosystem.FetchReleaseNotesParams
	EcosystemPluginErrorData         = ecosystem.PluginErrorData
	EcosystemHostLogParams           = ecosystem.HostLogParams
	EcosystemHostLogLevel            = ecosystem.HostLogLevel
)

// The levels of an ecosystem plugin's `host.log`.
const (
	EcosystemHostLogLevelDebug = ecosystem.HostLogLevelDebug
	EcosystemHostLogLevelInfo  = ecosystem.HostLogLevelInfo
	EcosystemHostLogLevelWarn  = ecosystem.HostLogLevelWarn
	EcosystemHostLogLevelError = ecosystem.HostLogLevelError
)

// EcosystemDocumentJSON is the ecosystem interface's document, as JSON.
const EcosystemDocumentJSON = ecosystem.DocumentJSON

// NewEcosystemComponent serves an ecosystem plugin's side of the interface over stream, eg: doupjsonrpc.Stdio(). Most
// plugins use ServeEcosystem instead.
func NewEcosystemComponent(stream io.ReadWriteCloser, newExports func(EcosystemImports) EcosystemExports,
	opts ...doupjsonrpc.Option,
) *doupjsonrpc.Conn {
	return ecosystem.NewComponent(stream, newExports, opts...)
}

// NewEcosystemPeer serves the host's side of the ecosystem interface over stream, eg: the stdin & stdout of a plugin's
// container.
func NewEcosystemPeer(stream io.ReadWriteCloser, newImports func(*EcosystemExportsClient) EcosystemImports,
	opts ...doupjsonrpc.Option,
) *doupjsonrpc.Conn {
	return ecosystem.NewPeer(stream, newImports, opts...)
}

// The platform interface, described by platform.openrpc.yaml.
type (
	// PlatformExports are the methods a platform plugin implements & the host calls.
	PlatformExports = platform.Exports
	// PlatformImports are the methods the host implements & a platform plugin calls.
	PlatformImports = platform.Imports
	// PlatformExportsClient calls a platform plugin's methods, from the host.
	PlatformExportsClient = platform.ExportsClient

	PullRequest           = platform.PullRequest
	PullRequestContent    = platform.PullRequestContent
	RemoteBranches        = platform.RemoteBranches
	RemoteBranch          = platform.RemoteBranch
	BranchComparison      = platform.BranchComparison
	CreatePrParams        = platform.CreatePrParams
	UpdatePrParams        = platform.UpdatePrParams
	ClosePrParams         = platform.ClosePrParams
	ListOpenPrsParams     = platform.ListOpenPrsParams
	ListClosedPrsParams   = platform.ListClosedPrsParams
	ListNewPrsParams      = platform.ListNewPrsParams
	InspectBranchesParams = platform.InspectBranchesParams

	PlatformPluginErrorData = platform.PluginErrorData
	PlatformHostLogParams   = platform.HostLogParams
	PlatformHostLogLevel    = platform.HostLogLevel
)

// The levels of a platform plugin's `host.log`.
const (
	PlatformHostLogLevelDebug = platform.HostLogLevelDebug
	PlatformHostLogLevelInfo  = platform.HostLogLevelInfo
	PlatformHostLogLevelWarn  = platform.HostLogLevelWarn
	PlatformHostLogLevelError = platform.HostLogLevelError
)

// PlatformDocumentJSON is the platform interface's document, as JSON.
const PlatformDocumentJSON = platform.DocumentJSON

// NewPlatformComponent serves a platform plugin's side of the interface over stream, eg: doupjsonrpc.Stdio(). Most
// plugins use ServePlatform instead.
func NewPlatformComponent(stream io.ReadWriteCloser, newExports func(PlatformImports) PlatformExports,
	opts ...doupjsonrpc.Option,
) *doupjsonrpc.Conn {
	return platform.NewComponent(stream, newExports, opts...)
}

// NewPlatformPeer serves the host's side of the platform interface over stream, eg: the stdin & stdout of a plugin's
// container.
func NewPlatformPeer(stream io.ReadWriteCloser, newImports func(*PlatformExportsClient) PlatformImports,
	opts ...doupjsonrpc.Option,
) *doupjsonrpc.Conn {
	return platform.NewPeer(stream, newImports, opts...)
}

// The notes interface, described by notes.openrpc.yaml.
type (
	// NotesExports are the methods a notes plugin implements & the host calls.
	NotesExports = notes.Exports
	// NotesImports are the methods the host implements & a notes plugin calls.
	NotesImports = notes.Imports
	// NotesExportsClient calls a notes plugin's methods, from the host.
	NotesExportsClient = notes.ExportsClient

	NotesReleaseNote             = notes.ReleaseNote
	NotesFetchReleaseNotesParams = notes.FetchReleaseNotesParams
	NotesPluginErrorData         = notes.PluginErrorData
	NotesHostLogParams           = notes.HostLogParams
	NotesHostLogLevel            = notes.HostLogLevel
)

// The levels of a notes plugin's `host.log`.
const (
	NotesHostLogLevelDebug = notes.HostLogLevelDebug
	NotesHostLogLevelInfo  = notes.HostLogLevelInfo
	NotesHostLogLevelWarn  = notes.HostLogLevelWarn
	NotesHostLogLevelError = notes.HostLogLevelError
)

// NotesDocumentJSON is the notes interface's document, as JSON.
const NotesDocumentJSON = notes.DocumentJSON

// NewNotesComponent serves a notes plugin's side of the interface over stream, eg: doupjsonrpc.Stdio(). Most plugins
// use ServeNotes instead.
func NewNotesComponent(stream io.ReadWriteCloser, newExports func(NotesImports) NotesExports,
	opts ...doupjsonrpc.Option,
) *doupjsonrpc.Conn {
	return notes.NewComponent(stream, newExports, opts...)
}

// NewNotesPeer serves the host's side of the notes interface over stream, eg: the stdin & stdout of a plugin's
// container.
func NewNotesPeer(stream io.ReadWriteCloser, newImports func(*NotesExportsClient) NotesImports,
	opts ...doupjsonrpc.Option,
) *doupjsonrpc.Conn {
	return notes.NewPeer(stream, newImports, opts...)
}

// The errors the plugin methods declare, shared by every interface, recognised with errors.Is. Answer a call with one
// through NewError.
var (
	ErrInvalidConfig    = ecosystem.ErrInvalidConfig
	ErrInvalidInput     = ecosystem.ErrInvalidInput
	ErrInvalidWorkspace = ecosystem.ErrInvalidWorkspace
	ErrNotFound         = ecosystem.ErrNotFound
	ErrHTTP             = ecosystem.ErrHTTP
	ErrInvalidResponse  = ecosystem.ErrInvalidResponse
	ErrIo               = ecosystem.ErrIo
	ErrContainer        = ecosystem.ErrContainer
	ErrUnsupported      = ecosystem.ErrUnsupported
	ErrOther            = ecosystem.ErrOther
)

// The errors `host.run` declares.
var (
	ErrRunNotPermitted   = ecosystem.ErrRunNotPermitted
	ErrRunInvalidRequest = ecosystem.ErrRunInvalidRequest
	ErrRunFailed         = ecosystem.ErrRunFailed
	ErrRunExited         = ecosystem.ErrRunExited
)

// ServeEcosystem serves an ecosystem plugin on the process's standard input & output until its standard input closes,
// then returns nil, or the connection's error when it ended any other way.
func ServeEcosystem(newExports func(EcosystemImports) EcosystemExports) error {
	return src.ServeEcosystem(newExports)
}

// ServePlatform serves a platform plugin on the process's standard input & output until its standard input closes,
// then returns nil, or the connection's error when it ended any other way.
func ServePlatform(newExports func(PlatformImports) PlatformExports) error {
	return src.ServePlatform(newExports)
}

// ServeNotes serves a notes plugin on the process's standard input & output until its standard input closes, then
// returns nil, or the connection's error when it ended any other way.
func ServeNotes(newExports func(NotesImports) NotesExports) error {
	return src.ServeNotes(newExports)
}

// EcosystemLogHandler is a slog.Handler that sends each record to the host as `host.log`. Log with the ctx of the call
// being handled, & the record carries that call's trace context. Only opts' Level & ReplaceAttr are used.
func EcosystemLogHandler(host EcosystemImports, opts *slog.HandlerOptions) slog.Handler {
	return src.EcosystemLogHandler(host, opts)
}

// PlatformLogHandler is a slog.Handler that sends each record to the host as `host.log`. Log with the ctx of the call
// being handled, & the record carries that call's trace context. Only opts' Level & ReplaceAttr are used.
func PlatformLogHandler(host PlatformImports, opts *slog.HandlerOptions) slog.Handler {
	return src.PlatformLogHandler(host, opts)
}

// NotesLogHandler is a slog.Handler that sends each record to the host as `host.log`. Log with the ctx of the call
// being handled, & the record carries that call's trace context. Only opts' Level & ReplaceAttr are used.
func NotesLogHandler(host NotesImports, opts *slog.HandlerOptions) slog.Handler {
	return src.NotesLogHandler(host, opts)
}

// NewError returns an error of kind, eg: ErrNotFound, to answer a call with. Its message only describes its own
// context, eg: "failed to read Cargo.toml", & its causes are the messages of cause's unwrap chain, outermost first.
func NewError(kind *doupjsonrpc.Error, message string, cause error) *doupjsonrpc.Error {
	return src.NewError(kind, message, cause)
}

// Causes returns the messages of err's unwrap chain, outermost first, as NewError puts them in an error's data.
func Causes(err error) []string { return src.Causes(err) }
