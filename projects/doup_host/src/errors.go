package src

import (
	"errors"
	"fmt"
	"strings"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
)

var (
	// ErrClosed is returned by a host, plugin or container that has been closed, & by calls a close cut short.
	ErrClosed = errors.New("doup host: closed")
	// ErrReadOnlyWorkspace is returned by ApplyUpdates on a container started on a read-only workspace.
	ErrReadOnlyWorkspace = errors.New(
		"doup host: the workspace is read-only, start a container on a writable one to update",
	)
	// ErrUpdateInProgress is returned by ApplyUpdates while another update is in flight on the same container.
	ErrUpdateInProgress = errors.New("doup host: an update is already in progress on this container")
)

// NotLockedError is returned by Resolve for a plugin whose image the lock file doesn't pin.
type NotLockedError struct {
	Plugin string
	// Use is the plugin's `use`, eg: `ghcr.io/acme/doup-npm:1.2.3`.
	Use string
}

func (e *NotLockedError) Error() string {
	return fmt.Sprintf("plugin %q (%s) is not locked, run `doup lock` to pin it to a digest", e.Plugin, e.Use)
}

// ProxyNotLockedError is returned by ResolveProxy for a proxy image the lock file doesn't pin.
type ProxyNotLockedError struct {
	// Image is the proxy image as configured, eg: `ghcr.io/brad-jones/doup-openspec/proxy:latest`.
	Image string
}

func (e *ProxyNotLockedError) Error() string {
	return fmt.Sprintf("the proxy image %s is not locked, run `doup lock` to pin it to a digest", e.Image)
}

// UnsupportedPluginError is returned by Resolve for a plugin doup can't run yet, eg: a script.
type UnsupportedPluginError struct {
	Plugin string
	Use    string
	Reason string
}

func (e *UnsupportedPluginError) Error() string {
	return fmt.Sprintf("plugin %q (%s) is not supported: %s", e.Plugin, e.Use, e.Reason)
}

// OIDCNeedsProxyError is returned when loading a plugin whose config references an OIDC secret while the proxy is
// disabled, as only the proxy can mint one.
type OIDCNeedsProxyError struct {
	Plugin string
	Secret string
}

func (e *OIDCNeedsProxyError) Error() string {
	return fmt.Sprintf("plugin %q references the OIDC secret %q, which needs the proxy, but the proxy is disabled",
		e.Plugin, e.Secret)
}

// ProxyError is returned when loading a plugin that needs the proxy, once the proxy failed to start or exited.
type ProxyError struct {
	// ExitCode is the proxy's exit code, -1 when it didn't exit, eg: it failed to start.
	ExitCode int
	// Stderr is the tail of the proxy's standard error.
	Stderr string
	// Err is why the proxy failed, when it didn't simply exit.
	Err error
}

func (e *ProxyError) Error() string {
	var b strings.Builder
	b.WriteString("doup proxy")
	switch {
	case e.Err != nil:
		fmt.Fprintf(&b, " failed: %v", e.Err)
	default:
		fmt.Fprintf(&b, " exited with code %d", e.ExitCode)
	}
	if e.Stderr != "" {
		fmt.Fprintf(&b, ", its stderr ended with: %s", e.Stderr)
	}
	return b.String()
}

func (e *ProxyError) Unwrap() error { return e.Err }

// ErrorKind is the kind of a plugin error, as the plugin interfaces declare it.
type ErrorKind string

// The kinds of plugin error.
const (
	KindInvalidConfig    ErrorKind = "InvalidConfig"
	KindInvalidInput     ErrorKind = "InvalidInput"
	KindInvalidWorkspace ErrorKind = "InvalidWorkspace"
	KindNotFound         ErrorKind = "NotFound"
	KindHTTP             ErrorKind = "Http"
	KindInvalidResponse  ErrorKind = "InvalidResponse"
	KindIo               ErrorKind = "Io"
	KindContainer        ErrorKind = "Container"
	KindUnsupported      ErrorKind = "Unsupported"
	KindOther            ErrorKind = "Other"
)

// kindCodes are the codes of the plugin error kinds, shared by both interfaces.
var kindCodes = map[int64]ErrorKind{
	-32020: KindInvalidConfig, -32021: KindInvalidInput, -32022: KindInvalidWorkspace, -32023: KindNotFound,
	-32024: KindHTTP, -32025: KindInvalidResponse, -32026: KindIo, -32027: KindContainer, -32028: KindUnsupported,
	-32029: KindOther,
}

// PluginError is an error a plugin answered a call with. errors.Is matches it against doup_plugin's errors of the same
// kind, eg: `errors.Is(err, doupplugin.ErrNotFound)`. Its message & causes are masked.
type PluginError struct {
	Plugin string
	Method string
	Kind   ErrorKind
	// Code is the JSON-RPC code the plugin answered with.
	Code    int64
	Message string
	// Causes are the messages of the error's causes, outermost first.
	Causes []string
}

func (e *PluginError) Error() string {
	msg := fmt.Sprintf("plugin %q failed %s (%s): %s", e.Plugin, e.Method, e.Kind, e.Message)
	for _, cause := range e.Causes {
		msg += ": " + cause
	}
	return msg
}

// Is matches a *doupjsonrpc.Error of the same code, eg: one of doup_plugin's declared errors.
func (e *PluginError) Is(target error) bool {
	t, ok := target.(*doupjsonrpc.Error)
	return ok && t != nil && t.Code == e.Code
}

// InvalidResponseError is returned when a plugin answers with a result that doesn't match its method's schema.
type InvalidResponseError struct {
	Plugin   string
	Method   string
	Problems []string
}

func (e *InvalidResponseError) Error() string {
	return fmt.Sprintf("plugin %q answered %s with an invalid result: %s", e.Plugin, e.Method,
		strings.Join(e.Problems, "; "))
}

// CrashedError is returned by every call to a container whose plugin exited, in flight or later.
type CrashedError struct {
	Plugin   string
	ExitCode int
	// Stderr is the last 4 KiB of the plugin's standard error, masked.
	Stderr string
}

func (e *CrashedError) Error() string {
	msg := fmt.Sprintf("plugin %q crashed with exit code %d", e.Plugin, e.ExitCode)
	if e.Stderr != "" {
		msg += ", its stderr ended with: " + e.Stderr
	}
	return msg
}

// IsUnsupported reports whether err means a plugin doesn't implement a method: it answered "unsupported", or "method
// not found", eg: because it is of the wrong kind.
func IsUnsupported(err error) bool {
	var pe *PluginError
	return errors.As(err, &pe) && pe.Kind == KindUnsupported
}
