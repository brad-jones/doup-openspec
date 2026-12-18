// Package doupsandbox runs the containers doup needs behind an intent based API: one gateway that can reach the
// network, sandboxes that can only reach that gateway, & plugins started or tools run in them. The runtime behind it
// is a strategy, see the README.
package doupsandbox

import (
	"context"

	"github.com/brad-jones/doup-openspec/projects/doup_sandbox/src"
)

const (
	// ManagedLabel is on every container & network the Docker strategy creates, eg:
	// `docker ps -a --filter label=dev.doup.managed`.
	ManagedLabel = src.ManagedLabel
	// SessionLabel holds the session (see Runtime.Session) that created a container or network.
	SessionLabel = src.SessionLabel
	// ReaperLabel is on reaper containers only, holding the session they reap.
	ReaperLabel = src.ReaperLabel
	// DefaultReaperImage is the Ryuk image run as the Docker strategy's reaper.
	DefaultReaperImage = src.DefaultReaperImage

	// PullStarted, PullProgress, PullPartDone & PullEnded are the kinds of PullEvent.
	PullStarted  = src.PullStarted
	PullProgress = src.PullProgress
	PullPartDone = src.PullPartDone
	PullEnded    = src.PullEnded

	Stdout = src.Stdout
	Stderr = src.Stderr
)

var (
	// ErrClosed is returned by a Runtime, Sandbox or Process that has been closed, & by waiting on a process that was
	// killed because its sandbox or runtime was closed.
	ErrClosed = src.ErrClosed
	// ErrGatewayStarted is returned by StartGateway when the runtime already has a gateway.
	ErrGatewayStarted = src.ErrGatewayStarted
)

type (
	Runtime       = src.Runtime
	DockerOptions = src.DockerOptions
	PullEvent     = src.PullEvent
	PullEventKind = src.PullEventKind
	ReaperOptions = src.ReaperOptions
	PruneReport   = src.PruneReport

	Spec   = src.Spec
	Mount  = src.Mount
	File   = src.File
	Stream = src.Stream
	Result = src.Result

	GatewaySpec = src.GatewaySpec
	Gateway     = src.Gateway
	SandboxSpec = src.SandboxSpec
	Sandbox     = src.Sandbox
	Process     = src.Process

	DaemonUnreachableError = src.DaemonUnreachableError
	EngineTooOldError      = src.EngineTooOldError
	ImagePullError         = src.ImagePullError
	InvalidSpecError       = src.InvalidSpecError
	ExitError              = src.ExitError
)

// OpenDocker opens a runtime backed by the Docker daemon, found the way the docker CLI finds it (`DOCKER_HOST`,
// `DOCKER_CONTEXT`, the current context, the default socket). It needs Docker Engine 28 or newer.
func OpenDocker(ctx context.Context, options DockerOptions) (*Runtime, error) {
	return src.OpenDocker(ctx, options)
}

// OwnerOf is the `uid:gid` owning path, for Spec.User, empty when it can't be read & on Windows.
func OwnerOf(path string) string {
	return src.OwnerOf(path)
}

// IsLocalImageID is whether image is a local image ID (`sha256:` & 64 hex chars), as Runtime.LocalImage gives, rather
// than a reference to an image in a registry.
func IsLocalImageID(image string) bool {
	return src.IsLocalImageID(image)
}
