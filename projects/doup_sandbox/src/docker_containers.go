package src

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"sort"
	"sync"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	ctypes "github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

// outsideNetwork is the daemon's default network, the gateway's route out.
const outsideNetwork = "bridge"

// createOptions translates a (normalized) spec into what the daemon is asked to create. Every container drops every
// capability but those granted & can't gain privileges (ADR-0006 safeguard 2). It's never privileged.
func createOptions(spec *Spec, at placement, session string) client.ContainerCreateOptions {
	config := &ctypes.Config{
		Image:        spec.Image,
		Entrypoint:   spec.Entrypoint,
		Cmd:          spec.Command,
		Env:          spec.Env,
		WorkingDir:   spec.WorkingDir,
		User:         spec.User,
		Labels:       labels(session, string(at.role)),
		AttachStdout: true,
		AttachStderr: true,
		AttachStdin:  at.stdin,
		OpenStdin:    at.stdin,
		StdinOnce:    at.stdin,
	}
	networkMode := outsideNetwork
	if at.network != nil {
		networkMode = at.network.name()
	}
	hostConfig := &ctypes.HostConfig{
		NetworkMode:    ctypes.NetworkMode(networkMode),
		CapDrop:        []string{"ALL"},
		CapAdd:         append([]string(nil), spec.Capabilities...),
		SecurityOpt:    []string{"no-new-privileges"},
		ReadonlyRootfs: spec.ReadOnlyRoot,
	}
	for _, m := range spec.Mounts {
		hostConfig.Mounts = append(hostConfig.Mounts, mount.Mount{
			Type:     mount.TypeBind,
			Source:   m.Source,
			Target:   m.Target,
			ReadOnly: m.ReadOnly,
		})
	}
	return client.ContainerCreateOptions{
		Name:       "doup-" + string(at.role) + "-" + randomHex(6),
		Config:     config,
		HostConfig: hostConfig,
	}
}

// filesArchive is a tar of files, with their missing parent directories, to extract at `/`. Everything is owned by
// root.
func filesArchive(files []File) ([]byte, error) {
	dirs := map[string]bool{}
	for _, f := range files {
		for dir := path.Dir(f.Path); dir != "/"; dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	sortedDirs := make([]string, 0, len(dirs))
	for dir := range dirs {
		sortedDirs = append(sortedDirs, dir)
	}
	sort.Strings(sortedDirs)

	var buffer bytes.Buffer
	archive := tar.NewWriter(&buffer)
	now := time.Now()
	for _, dir := range sortedDirs {
		if err := archive.WriteHeader(&tar.Header{
			Typeflag: tar.TypeDir, Name: dir[1:] + "/", Mode: 0o755, ModTime: now, Format: tar.FormatPAX,
		}); err != nil {
			return nil, err
		}
	}
	for _, f := range files {
		if err := archive.WriteHeader(&tar.Header{
			Typeflag: tar.TypeReg, Name: f.Path[1:], Mode: int64(f.Mode.Perm()), Size: int64(len(f.Content)),
			ModTime: now, Format: tar.FormatPAX,
		}); err != nil {
			return nil, err
		}
		if _, err := archive.Write(f.Content); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// start creates a container, writes its files, waits on & attaches to it & starts it. Waiting & attaching before it
// starts means neither its exit nor any of its output is missed.
func (s *dockerStrategy) start(ctx context.Context, spec *Spec, at placement, stdout, stderr io.Writer) (
	container, error,
) {
	s.startReaper()
	created, err := s.client.ContainerCreate(ctx, createOptions(spec, at, s.sess))
	if err != nil {
		return nil, fmt.Errorf("create a container of %s: %w", spec.Image, err)
	}
	c := &dockerContainer{s: s, id: created.ID, exit: make(chan exit, 1), drain: make(chan struct{})}
	fail := func(err error) (container, error) {
		removeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
		defer cancel()
		if removeErr := c.remove(removeCtx); removeErr != nil {
			s.logger.WarnContext(ctx, "failed to remove a container", "image", spec.Image, "error", removeErr)
		}
		return nil, err
	}

	if len(spec.Files) > 0 {
		archive, err := filesArchive(spec.Files)
		if err != nil {
			return fail(fmt.Errorf("archive the files of a container of %s: %w", spec.Image, err))
		}
		if _, err := s.client.CopyToContainer(ctx, c.id, client.CopyToContainerOptions{
			DestinationPath: "/", Content: bytes.NewReader(archive),
		}); err != nil {
			return fail(fmt.Errorf("write the files of a container of %s: %w", spec.Image, err))
		}
	}

	wait := s.client.ContainerWait(s.ctx, c.id, client.ContainerWaitOptions{
		Condition: ctypes.WaitConditionNextExit,
	})
	attached, err := s.client.ContainerAttach(s.ctx, c.id, client.ContainerAttachOptions{
		Stream: true, Stdin: at.stdin, Stdout: true, Stderr: true,
	})
	if err != nil {
		return fail(fmt.Errorf("attach to a container of %s: %w", spec.Image, err))
	}
	c.attached = &attached
	c.hasStdin = at.stdin
	go func() {
		defer close(c.drain)
		_, _ = stdcopy.StdCopy(stdout, stderr, attached.Reader)
	}()
	go func() {
		select {
		case result := <-wait.Result:
			var err error
			if result.Error != nil && result.Error.Message != "" {
				err = fmt.Errorf("wait for a container of %s: %s", spec.Image, result.Error.Message)
			}
			c.exit <- exit{code: int(result.StatusCode), err: err}
		case err := <-wait.Error:
			c.exit <- exit{code: -1, err: fmt.Errorf("wait for a container of %s: %w", spec.Image, err)}
		}
	}()

	if _, err := s.client.ContainerStart(ctx, c.id, client.ContainerStartOptions{}); err != nil {
		return fail(fmt.Errorf("start a container of %s: %w", spec.Image, err))
	}
	return c, nil
}

// dockerContainer is a container on the daemon.
type dockerContainer struct {
	s        *dockerStrategy
	id       string
	attached *client.ContainerAttachResult
	hasStdin bool
	exit     chan exit
	drain    chan struct{}

	removeOnce sync.Once
	removeErr  error
}

func (c *dockerContainer) stdin() io.WriteCloser {
	if !c.hasStdin {
		return nil
	}
	return stdinWriter{c.attached}
}

func (c *dockerContainer) exited() <-chan exit      { return c.exit }
func (c *dockerContainer) drained() <-chan struct{} { return c.drain }

// remove force removes the container, then closes the attachment, which ends its output.
func (c *dockerContainer) remove(ctx context.Context) error {
	c.removeOnce.Do(func() {
		c.removeErr = c.s.removeContainer(ctx, c.id)
		if c.attached != nil {
			c.attached.Close()
		} else {
			// Never attached, so there's no output to wait for.
			close(c.drain)
		}
	})
	return c.removeErr
}

// stdinWriter is a container's stdin.
type stdinWriter struct {
	attached *client.ContainerAttachResult
}

func (w stdinWriter) Write(p []byte) (int, error) {
	return w.attached.Conn.Write(p)
}

func (w stdinWriter) Close() error {
	return w.attached.CloseWrite()
}
