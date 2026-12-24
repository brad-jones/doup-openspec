// Package douphost is the doup plugin host: it turns config into running plugins. It resolves a plugin to a locked
// image, starts the proxy on demand as the runtime's gateway, gives each plugin a sandbox & a proxy session of its own,
// starts its containers with their config as env vars, calls them through typed methods & runs their tools. See
// README.md.
package douphost

import (
	"context"
	"net/http"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/brad-jones/doup-openspec/projects/doup_host/src"
)

// The host, its plugins & their containers.
type (
	// Host turns config into running plugins. Close it after its plugins.
	Host = src.Host
	// Options configure a Host. Only Runtime is required.
	Options = src.Options
	// PluginSpec is everything the host needs to load a plugin, see Resolve.
	PluginSpec = src.PluginSpec
	// ScriptSpec is a script plugin's script, read when it was resolved.
	ScriptSpec = src.ScriptSpec
	// Workspace is the dir an ecosystem container works on.
	Workspace = src.Workspace
	// ContainerObserver is told of a container's tool runs & plugin messages, see Workspace.Observer.
	ContainerObserver = src.ContainerObserver
	// ToolObserver is told of one tool run's output & end.
	ToolObserver = src.ToolObserver
	// Ecosystem is a loaded ecosystem plugin.
	Ecosystem = src.Ecosystem
	// EcosystemContainer is a running ecosystem plugin, on one workspace.
	EcosystemContainer = src.EcosystemContainer
	// Platform is a loaded platform plugin.
	Platform = src.Platform
	// PlatformContainer is a running platform plugin.
	PlatformContainer = src.PlatformContainer
	// NotesContainer is a running notes plugin of an ecosystem, see Ecosystem.Notes.
	NotesContainer = src.NotesContainer
)

// The errors, recognised with errors.As & errors.Is.
type (
	NotLockedError         = src.NotLockedError
	UnsupportedPluginError = src.UnsupportedPluginError
	OIDCNeedsProxyError    = src.OIDCNeedsProxyError
	ProxyError             = src.ProxyError
	PluginError            = src.PluginError
	InvalidResponseError   = src.InvalidResponseError
	CrashedError           = src.CrashedError
	// UnknownNotesPluginError is a notes plugin an ecosystem's image doesn't declare.
	UnknownNotesPluginError = src.UnknownNotesPluginError
	// InvalidNotesPluginError is a notes plugin label whose value isn't an image pinned by digest.
	InvalidNotesPluginError = src.InvalidNotesPluginError
	// ErrorKind is the kind of a PluginError.
	ErrorKind = src.ErrorKind
)

// The kinds of plugin error.
const (
	KindInvalidConfig    = src.KindInvalidConfig
	KindInvalidInput     = src.KindInvalidInput
	KindInvalidWorkspace = src.KindInvalidWorkspace
	KindNotFound         = src.KindNotFound
	KindHTTP             = src.KindHTTP
	KindInvalidResponse  = src.KindInvalidResponse
	KindIo               = src.KindIo
	KindContainer        = src.KindContainer
	KindUnsupported      = src.KindUnsupported
	KindOther            = src.KindOther
)

var (
	// ErrClosed is returned by a host, plugin or container that has been closed.
	ErrClosed = src.ErrClosed
	// ErrReadOnlyWorkspace is returned by ApplyUpdates on a container started read-only.
	ErrReadOnlyWorkspace = src.ErrReadOnlyWorkspace
	// ErrUpdateInProgress is returned by ApplyUpdates while another update is in flight on the same container.
	ErrUpdateInProgress = src.ErrUpdateInProgress
	// ErrNoIDTokenSource is returned by an ID token source that can't issue a token where doup runs.
	ErrNoIDTokenSource = src.ErrNoIDTokenSource
)

const (
	// DefaultVersion is the host's version when Options.Version is empty, the tag of the locally built proxy image.
	DefaultVersion = src.DefaultVersion
	// DefaultProxyRepository is the official proxy image, tagged with the doup version.
	DefaultProxyRepository = src.DefaultProxyRepository
	// ProxyAlias & ProxyPort are where plugins reach the proxy.
	ProxyAlias = src.ProxyAlias
	ProxyPort  = src.ProxyPort
	// CAPath is where a container finds the proxy's CA certificate.
	CAPath = src.CAPath
	// NotesLabelPrefix starts the labels an ecosystem's image declares its notes plugins with.
	NotesLabelPrefix = src.NotesLabelPrefix
	// ToolTimeout bounds a tool's run, its pull included.
	ToolTimeout = src.ToolTimeout
	// ScriptDir is where a script plugin's container holds its script, & runs it from.
	ScriptDir = src.ScriptDir
)

// New makes a host. Nothing is started until a plugin is loaded.
func New(ctx context.Context, opts Options) (*Host, error) { return src.New(ctx, opts) }

// Resolve turns a repo config's plugin into the image its containers run, pinned by digest: as is when its `use` is
// pinned, otherwise by its lock file entry. A plugin that isn't locked is a *NotLockedError. A TypeScript script plugin
// is read & identified by its content, & runs in the bot config's TypeScript runtime image once loaded, & a Python one
// is an *UnsupportedPluginError.
func Resolve(plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile) (PluginSpec, error) {
	return src.Resolve(plugin, lock)
}

// IsUnsupported reports whether err means a plugin doesn't implement a method.
func IsUnsupported(err error) bool { return src.IsUnsupported(err) }

// GitHubActionsIDToken returns an ID token source that asks GitHub Actions for one, the default Options.IDToken.
// client is http.DefaultClient when nil.
func GitHubActionsIDToken(client *http.Client) func(ctx context.Context, audience string) (string, error) {
	return src.GitHubActionsIDToken(client)
}
