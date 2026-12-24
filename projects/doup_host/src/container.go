package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"go.opentelemetry.io/otel/trace"
)

// container is one running plugin process & the connection to it.
type container struct {
	p    *plugin
	ws   *Workspace // nil for a platform or notes plugin
	proc *doupsandbox.Process
	conn *doupjsonrpc.Conn
	// scratch is its `/container-init`, empty unless its workspace is writable.
	scratch string
	stderr  *tailBuffer
	// slot holds its update, nil unless its workspace is writable.
	slot     *updateSlot
	updating atomic.Bool

	closed atomic.Bool
	// terminal is closed once the container's end is settled, termErr being what every call then fails with.
	terminal  chan struct{}
	termErr   error
	closeOnce sync.Once
	closeErr  error
}

// containerEnv is the env of a plugin's containers: its config first, then the proxy's, so a `with` key such as
// `https_proxy` can't point the plugin around the proxy.
func containerEnv(n *pluginNetwork) []string {
	return append(append([]string{}, n.env...), n.proxyEnv...)
}

// start starts a container of the plugin, per design D8, & returns once it is running.
func (p *plugin) start(ctx context.Context, ws *Workspace) (_ *container, err error) {
	ctx, span := tracer().Start(ctx, "plugin.start", trace.WithAttributes(
		attrPlugin.String(p.spec.Name), attrImage.String(p.spec.Image), attrRole.String(string(p.role))))
	defer func() { endSpan(span, p.net.masker, err) }()

	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}

	c := &container{p: p, ws: ws, stderr: newTail(), terminal: make(chan struct{})}
	spec := doupsandbox.Spec{Image: p.spec.Image, Env: containerEnv(p.net), Files: p.net.files}
	log := stderrLogger(p.h.logger, p.net.masker, p.spec.Name, c.stderr)
	spec.Output = func(_ doupsandbox.Stream, line string) { log(line) }
	if ws != nil {
		dir, err := filepath.Abs(ws.Dir)
		if err != nil {
			return nil, fmt.Errorf("doup host: the workspace %q: %w", ws.Dir, err)
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("doup host: the workspace %q isn't a dir", ws.Dir)
		}
		c.ws = &Workspace{Dir: dir, ReadOnly: ws.ReadOnly, Observer: ws.Observer, LogAttrs: ws.LogAttrs}
		spec.User = doupsandbox.OwnerOf(dir)
		spec.Mounts = []doupsandbox.Mount{{Source: dir, Target: "/workspace", ReadOnly: ws.ReadOnly}}
		if !ws.ReadOnly {
			if c.scratch, err = p.h.mkdirShared("init-"); err != nil {
				return nil, fmt.Errorf("doup host: making a scratch dir: %w", err)
			}
			spec.Mounts = append(spec.Mounts, doupsandbox.Mount{Source: c.scratch, Target: "/container-init"})
			c.slot = &updateSlot{}
		}
	}
	defer func() {
		if err != nil && c.scratch != "" {
			p.h.removeDir(c.scratch)
		}
	}()

	if p.spec.Script != nil {
		spec = scriptContainer(spec, p.spec.Script)
	}
	if c.proc, err = p.net.sandbox.Start(ctx, spec); err != nil {
		return nil, fmt.Errorf("doup host: starting plugin %q: %w", p.spec.Name, err)
	}
	stream := stdio{c.proc.Stdout(), c.proc.Stdin()}
	switch p.role {
	case roleEcosystem:
		c.conn = doupplugin.NewEcosystemPeer(stream,
			func(*doupplugin.EcosystemExportsClient) doupplugin.EcosystemImports { return &ecosystemImports{c} })
	case rolePlatform:
		c.conn = doupplugin.NewPlatformPeer(stream,
			func(*doupplugin.PlatformExportsClient) doupplugin.PlatformImports { return &platformImports{c} })
	case roleNotes:
		c.conn = doupplugin.NewNotesPeer(stream,
			func(*doupplugin.NotesExportsClient) doupplugin.NotesImports { return &notesImports{c} })
	}
	go c.watch()

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		_ = c.close(context.WithoutCancel(ctx))
		return nil, ErrClosed
	}
	p.containers[c] = struct{}{}
	p.mu.Unlock()
	return c, nil
}

// watch settles the container's end, once, when its process has finished: exited with all of its stderr delivered &
// its stdout ended. Every call in flight & every later one then fails with the same error.
func (c *container) watch() {
	<-c.proc.Finished()
	code, waitErr := c.proc.Wait(context.Background())
	if c.closed.Load() || errors.Is(waitErr, doupsandbox.ErrClosed) {
		c.termErr = ErrClosed
	} else {
		c.termErr = &CrashedError{Plugin: c.p.spec.Name, ExitCode: code, Stderr: c.stderr.String()}
		c.p.h.logger.Warn("a plugin crashed", slog.String("plugin", c.p.spec.Name), slog.Int("exit_code", code))
	}
	close(c.terminal)
	_ = c.conn.Close()
}

// close stops & removes the container, killing its tools first, & removes its scratch dir. It is marked closed first,
// so a stop it causes isn't reported as a crash.
func (c *container) close(ctx context.Context) error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		if c.slot != nil {
			c.slot.end()
		}
		_ = c.conn.Close()
		c.closeErr = c.proc.Stop(ctx)
		select {
		case <-c.terminal:
		case <-ctx.Done():
		}
		if c.scratch != "" {
			c.p.h.removeDir(c.scratch)
		}
		c.p.mu.Lock()
		delete(c.p.containers, c)
		c.p.mu.Unlock()
	})
	return c.closeErr
}

// ecosystemImports are the host's methods an ecosystem container calls.
type ecosystemImports struct{ c *container }

func (i *ecosystemImports) HostVersion(context.Context) (string, error) {
	return i.c.p.h.opts.Version, nil
}

func (i *ecosystemImports) HostLog(ctx context.Context, params doupplugin.EcosystemHostLogParams) error {
	i.c.log(ctx, string(params.Level), params.Message, params.Attributes)
	return nil
}

func (i *ecosystemImports) HostRun(ctx context.Context, params doupplugin.HostRunParams) (doupplugin.RunOutput, error) {
	return i.c.hostRun(ctx, params.Request)
}

// platformImports are the host's methods a platform container calls.
type platformImports struct{ c *container }

func (i *platformImports) HostVersion(context.Context) (string, error) {
	return i.c.p.h.opts.Version, nil
}

func (i *platformImports) HostLog(ctx context.Context, params doupplugin.PlatformHostLogParams) error {
	i.c.log(ctx, string(params.Level), params.Message, params.Attributes)
	return nil
}

// notesImports are the host's methods a notes container calls.
type notesImports struct{ c *container }

func (i *notesImports) HostVersion(context.Context) (string, error) {
	return i.c.p.h.opts.Version, nil
}

func (i *notesImports) HostLog(ctx context.Context, params doupplugin.NotesHostLogParams) error {
	i.c.log(ctx, string(params.Level), params.Message, params.Attributes)
	return nil
}

// log logs a plugin's `host.log` record, & tells the workspace's observer of its message, if it has one.
func (c *container) log(ctx context.Context, level, message string, attributes map[string]any) {
	pluginLog(ctx, c.p.h.logger, c.p.net.masker, c.p.spec.Name, level, message, attributes)
	if c.ws != nil && c.ws.Observer != nil {
		m := c.p.net.masker
		if message := cleanLine(strings.ReplaceAll(message, "\n", " ")); message != "" {
			c.ws.Observer.PluginLogged(m.mask(level), m.mask(message))
		}
	}
}
