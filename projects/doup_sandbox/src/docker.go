package src

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"
	"golang.org/x/sync/singleflight"
)

const (
	// dockerEngine names the Docker daemon in errors.
	dockerEngine = "Docker Engine"
	// minDockerEngine is the first Docker Engine with isolated bridge gateways, which keep the host off a sandbox's
	// network.
	minDockerEngine = 28
)

// DockerOptions configure the Docker strategy.
type DockerOptions struct {
	// Logger gets warnings, eg: a container that couldn't be removed or a reaper that couldn't start. Discarded when
	// nil.
	Logger *slog.Logger

	// PullProgress is told how each image pull is going, one call at a time for a pull, though pulls of different
	// images may report at once. Nothing is reported for an image already present. Ignored when nil.
	PullProgress func(PullEvent)

	// Reaper configures the crash safety net, see ReaperOptions.
	Reaper ReaperOptions
}

// dockerStrategy runs containers with the Docker daemon.
type dockerStrategy struct {
	client *client.Client
	logger *slog.Logger
	sess   string

	// ctx lives until close, for work shared between callers & outliving them (pulls, attachments, the reaper).
	ctx    context.Context
	cancel context.CancelFunc

	pulls        singleflight.Group
	pullProgress func(PullEvent)
	reaper       reaper
	reaperOpts   ReaperOptions
}

// OpenDocker opens a runtime backed by the Docker daemon, found the way the docker CLI finds it (`DOCKER_HOST`,
// `DOCKER_CONTEXT`, the current context, the default socket). It fails with a *DaemonUnreachableError when the daemon
// can't be reached, & an *EngineTooOldError when it's older than Docker Engine 28.
func OpenDocker(ctx context.Context, options DockerOptions) (*Runtime, error) {
	clientOpts, err := clientOptions()
	if err != nil {
		return nil, err
	}
	cli, err := client.New(clientOpts...)
	if err != nil {
		return nil, fmt.Errorf("configure the docker client: %w", err)
	}
	s, err := newDockerStrategy(ctx, cli, options)
	if err != nil {
		_ = cli.Close()
		return nil, err
	}
	return newRuntime(s, options.Logger), nil
}

// newDockerStrategy wraps a client, which it then owns once it succeeds.
func newDockerStrategy(ctx context.Context, cli *client.Client, options DockerOptions) (*dockerStrategy, error) {
	if _, err := cli.Ping(ctx, client.PingOptions{NegotiateAPIVersion: true}); err != nil {
		return nil, &DaemonUnreachableError{Host: cli.DaemonHost(), Err: err}
	}
	version, err := cli.ServerVersion(ctx, client.ServerVersionOptions{})
	if err != nil {
		return nil, fmt.Errorf("get the docker version: %w", err)
	}
	if !supportsSandboxes(version.Version) {
		return nil, &EngineTooOldError{Engine: dockerEngine, Version: version.Version, Minimum: minDockerEngine}
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	strategyCtx, cancel := context.WithCancel(context.Background())
	return &dockerStrategy{
		client:       cli,
		logger:       logger,
		sess:         randomHex(8),
		ctx:          strategyCtx,
		cancel:       cancel,
		pullProgress: options.PullProgress,
		reaperOpts:   options.Reaper,
	}, nil
}

// supportsSandboxes reports whether a Docker Engine version (eg: "29.1.0") has isolated bridge gateways.
func supportsSandboxes(version string) bool {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	return err == nil && n >= minDockerEngine
}

func (s *dockerStrategy) name() string    { return "docker" }
func (s *dockerStrategy) session() string { return s.sess }

// close removes whatever this strategy created that's still around, disconnects the reaper & releases the client.
// Anything left after an error is removed by the reaper, or prune.
func (s *dockerStrategy) close(ctx context.Context) error {
	_, err := s.removeWhere(ctx, func(session string) bool { return session == s.sess })
	s.cancel()
	s.reaper.stop()
	return errors.Join(err, s.client.Close())
}

// removeContainer force removes (killing it when it's running) a container. A container that's gone is no error.
func (s *dockerStrategy) removeContainer(ctx context.Context, id string) error {
	_, err := s.client.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("remove container %s: %w", id, err)
	}
	return nil
}

// isNotFound reports whether the daemon said something doesn't exist.
func isNotFound(err error) bool {
	return cerrdefs.IsNotFound(err)
}

// randomHex is n random bytes, hex encoded.
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
