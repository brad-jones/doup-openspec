package src

import (
	"context"
	"errors"
	"fmt"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
)

// ErrClosed is returned by a Runtime, Sandbox or Process that has been closed, & by waiting on a process that was
// killed because its sandbox or runtime was closed.
var ErrClosed = errors.New("doupsandbox: closed")

// ErrGatewayStarted is returned by StartGateway when the runtime already has a gateway.
var ErrGatewayStarted = errors.New("doupsandbox: the runtime already has a gateway")

// DaemonUnreachableError is returned when opening a runtime can't reach what it runs containers with.
type DaemonUnreachableError struct {
	// Host is where it was looked for, eg: unix:///var/run/docker.sock.
	Host string
	Err  error
}

func (e *DaemonUnreachableError) Error() string {
	return fmt.Sprintf("the container runtime at %s is unreachable: %v", e.Host, e.Err)
}

func (e *DaemonUnreachableError) Unwrap() error { return e.Err }

// EngineTooOldError is returned when opening a runtime whose engine can't isolate sandboxes.
type EngineTooOldError struct {
	// Engine names it, eg: "Docker Engine".
	Engine string
	// Version is the engine's version, eg: "27.5.1".
	Version string
	// Minimum is the oldest major version that's supported, eg: 28.
	Minimum int
}

func (e *EngineTooOldError) Error() string {
	return fmt.Sprintf("%s %d or newer is needed to isolate sandboxes, found %s", e.Engine, e.Minimum, e.Version)
}

// ImagePullError is returned when an image is missing & can't be pulled.
type ImagePullError struct {
	Image string
	Err   error
}

func (e *ImagePullError) Error() string {
	return fmt.Sprintf("failed to pull %s: %v", e.Image, e.Err)
}

func (e *ImagePullError) Unwrap() error { return e.Err }

var (
	errInspectionFailed = errors.New("image inspection failed")
	errPullNotFound     = errors.New("not found")
	errPullDenied       = errors.New("access denied")
	errPullFailed       = errors.New("registry request failed")
)

// inspectError marks a failure to find out whether the runtime has an image, which isn't a pull's failure.
type inspectError struct{ err error }

func (e *inspectError) Error() string { return e.err.Error() }
func (e *inspectError) Unwrap() error { return e.err }

// SafeCause is why the image couldn't be pulled, with nothing from the runtime's own diagnostics, which may hold
// credentials: cancellation & deadlines are preserved, anything else is classified as not found, access denied, an
// inspection failure, a missing local image or a failed registry request.
func (e *ImagePullError) SafeCause() error {
	switch {
	case errors.Is(e.Err, errLocalImageMissing):
		return errLocalImageMissing
	case errors.Is(e.Err, context.Canceled):
		return context.Canceled
	case errors.Is(e.Err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.As(e.Err, new(*inspectError)):
		return errInspectionFailed
	case cerrdefs.IsNotFound(e.Err):
		return errPullNotFound
	case cerrdefs.IsUnauthorized(e.Err) || cerrdefs.IsPermissionDenied(e.Err):
		return errPullDenied
	default:
		return errPullFailed
	}
}

// InvalidSpecError is returned when a description can't be run as is. Nothing is pulled or created.
type InvalidSpecError struct {
	Reason string
}

func (e *InvalidSpecError) Error() string {
	return "invalid container spec: " + e.Reason
}

// ExitError is returned by Run when the container's command exits with a non-zero code. The output is in Result.
type ExitError struct {
	Image   string
	Command []string
	*Result
}

func (e *ExitError) Error() string {
	command := strings.Join(e.Command, " ")
	if command == "" {
		command = "the default command"
	} else {
		command = "`" + command + "`"
	}
	return fmt.Sprintf("%s in %s exited with code %d", command, e.Image, e.ExitCode)
}
