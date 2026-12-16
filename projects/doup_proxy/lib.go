// Package doupproxy is the doup proxy: the HTTP(S) forward proxy every plugin of a doup invocation reaches the network
// through, holding each plugin's rules & secrets in a session. It is controlled over its management interface,
// described by proxy.openrpc.yaml, whose peer side (the host's) is re-exported here. See README.md.
package doupproxy

import (
	"io"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/brad-jones/doup-openspec/projects/doup_proxy/gen/management"
	"github.com/brad-jones/doup-openspec/projects/doup_proxy/src"
)

// The proxy itself.
type (
	// Proxy is the doup proxy, controlled through its management interface, see Proxy.Serve.
	Proxy = src.Proxy
	// Options configure a Proxy. Every field is optional, most are only there for tests.
	Options = src.Options
	// Interfaces lists the proxy's addresses, each with its network's prefix.
	Interfaces = src.Interfaces
	// Resolver resolves a host to its IP addresses.
	Resolver = src.Resolver
	// Timeouts bound each request to a destination.
	Timeouts = src.Timeouts
)

// DefaultPort is the port the proxy listens on, on every address.
const DefaultPort = src.DefaultPort

// New makes a proxy, which does nothing until it's served & initialized.
func New(options Options) (*Proxy, error) { return src.New(options) }

// DefaultTimeouts are 30s to connect, then 5 minutes for the headers & between each part of the body.
func DefaultTimeouts() Timeouts { return src.DefaultTimeouts() }

// Version is the proxy's version.
func Version() string { return src.Version }

// Cache dirs, read & cleared without a proxy.
type (
	// CacheUsage is how many responses a cache dir holds & their total size in bytes.
	CacheUsage = src.CacheStats
)

// StatCache counts the responses in a cache dir & their size, without a proxy & without changing anything.
func StatCache(dir string) (CacheUsage, error) { return src.StatCacheDir(dir) }

// ClearCache removes every response from a cache dir, without a proxy. It keeps the salt & creates nothing.
func ClearCache(dir string) error { return src.ClearCacheDir(dir) }

// The peer side of the management interface, which the host drives the proxy with.
type (
	// ExportsClient calls the proxy's methods.
	ExportsClient = management.ExportsClient
	// Imports are the methods the host implements & the proxy calls.
	Imports = management.Imports

	InitializeParams         = management.InitializeParams
	InitializeResult         = management.InitializeResult
	SessionsOpenParams       = management.SessionsOpenParams
	SessionsCloseParams      = management.SessionsCloseParams
	HostLogParams            = management.HostLogParams
	HostLogLevel             = management.HostLogLevel
	HostRequestParams        = management.HostRequestParams
	HostIDTokenParams        = management.HostIDTokenParams
	CacheLimits              = management.CacheLimits
	BotNetwork               = management.BotNetwork
	Rules                    = management.Rules
	SessionID                = management.SessionID
	Session                  = management.Session
	Secret                   = management.Secret
	ValueSecret              = management.ValueSecret
	OIDCSecret               = management.OIDCSecret
	OIDCCredential           = management.OIDCCredential
	OIDCCredentialAzure      = management.OIDCCredentialAzure
	OIDCCredentialJfrog      = management.OIDCCredentialJfrog
	OIDCCredentialAws        = management.OIDCCredentialAws
	OIDCCredentialCloudsmith = management.OIDCCredentialCloudsmith
	OIDCCredentialGcp        = management.OIDCCredentialGcp
	OpenedSession            = management.OpenedSession
	CacheStats               = management.CacheStats
	RequestReport            = management.RequestReport
	RequestReportDecision    = management.RequestReportDecision
	RequestReportCache       = management.RequestReportCache
)

// The values of the management interface's enums.
const (
	HostLogLevelDebug = management.HostLogLevelDebug
	HostLogLevelInfo  = management.HostLogLevelInfo
	HostLogLevelWarn  = management.HostLogLevelWarn
	HostLogLevelError = management.HostLogLevelError

	RequestReportDecisionAllowed = management.RequestReportDecisionAllowed
	RequestReportDecisionDenied  = management.RequestReportDecisionDenied
	RequestReportDecisionError   = management.RequestReportDecisionError

	RequestReportCacheHit         = management.RequestReportCacheHit
	RequestReportCacheRevalidated = management.RequestReportCacheRevalidated
	RequestReportCacheMiss        = management.RequestReportCacheMiss
	RequestReportCacheBypass      = management.RequestReportCacheBypass
)

// The errors the proxy's methods declare, recognised with errors.Is.
var (
	ErrNotInitialized     = management.ErrNotInitialized
	ErrAlreadyInitialized = management.ErrAlreadyInitialized
	ErrInvalidSession     = management.ErrInvalidSession
	ErrSessionConflict    = management.ErrSessionConflict
)

// DocumentJSON is the proxy's management interface document, as JSON.
const DocumentJSON = management.DocumentJSON

// NewPeer serves the host's side of the management interface over stream, eg: the stdin & stdout of the proxy's
// container. It handles the proxy's calls with the Imports newImports returns, which may call the proxy through the
// ExportsClient it is given.
func NewPeer(stream io.ReadWriteCloser, newImports func(*ExportsClient) Imports, opts ...doupjsonrpc.Option,
) *doupjsonrpc.Conn {
	return management.NewPeer(stream, newImports, opts...)
}
