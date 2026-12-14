package src

import (
	"errors"
	"fmt"
	"strings"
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
