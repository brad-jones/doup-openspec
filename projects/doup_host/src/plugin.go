package src

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// Workspace is the dir an ecosystem container works on, mounted at `/workspace`.
type Workspace struct {
	// Dir is the workspace's path on the machine doup runs on. The container runs as its owner.
	Dir string
	// ReadOnly stops the plugin writing to it, eg: for discovery. A read-only container can't apply updates.
	ReadOnly bool
	// Observer, when set, is told of the container's tool runs & its plugin's `host.log` messages, masked.
	Observer ContainerObserver
	// LogAttrs tag the host's records of the container's tool runs, eg: the repo & action it is applying an update for.
	LogAttrs []slog.Attr
}

// ContainerObserver is told of a container's tool runs & plugin messages, as they happen. Every string it is given has
// every secret value the host holds for the plugin masked.
type ContainerObserver interface {
	// ToolStarted is a tool starting, with its image, command & dir, the working dir it runs in inside its container,
	// returning what to tell of that run. It may be called again before an earlier run has finished, when the plugin
	// runs tools at once.
	ToolStarted(image, command, dir string) ToolObserver
	// PluginLogged is a message the plugin logged with `host.log`, at its level, on one line & cleaned like a tool's
	// output, unless it is left blank.
	PluginLogged(level, message string)
}

// ToolObserver is told of one tool run. Its methods are never called concurrently.
type ToolObserver interface {
	// Output is a line the tool wrote, cleaned of terminal control sequences (what a terminal would show last of it),
	// never blank.
	Output(stream doupsandbox.Stream, line string)
	// Finished is the end of the run, after all its output: its exit code, or nil & why it couldn't run or was killed.
	Finished(exitCode *int, reason string)
}

// plugin is what both roles of loaded plugin share: its sandbox & session, & its containers.
type plugin struct {
	h    *Host
	spec PluginSpec
	role role
	net  *pluginNetwork
	// beforeClose, when set, runs first as the plugin is closed, by its own Close or the host's: an ecosystem's closes
	// its notes plugins.
	beforeClose func(context.Context) error

	mu         sync.Mutex
	closed     bool
	containers map[*container]struct{}
	// toolCache is the dir its tools share as `/container-cache`, made on first use.
	toolCache string
}

func (h *Host) load(ctx context.Context, spec PluginSpec, r role) (*plugin, error) {
	if h.isClosed() {
		return nil, ErrClosed
	}
	spec = h.scriptImage(spec)
	n, err := h.openNetwork(ctx, spec)
	if err != nil {
		return nil, err
	}
	p := &plugin{h: h, spec: spec, role: r, net: n, containers: map[*container]struct{}{}}
	if err := h.track(p); err != nil {
		_ = n.close(context.WithoutCancel(ctx))
		return nil, err
	}
	h.logger.Debug("loaded a plugin", slog.String("plugin", spec.Name), slog.String("role", string(r)),
		slog.String("image", spec.Image), slog.String("sandbox", n.kind.String()))
	return p, nil
}

// scriptImage gives a script plugin's spec its runtime image, which the bot admin picks, so its containers run it &
// spans & logs name it. An image plugin's spec is returned as is.
func (h *Host) scriptImage(spec PluginSpec) PluginSpec {
	if spec.Script != nil && spec.Image == "" {
		spec.Image = h.bot.TypeScriptImage()
	}
	return spec
}

// close closes the plugin's containers, its session & sandbox, & removes its tool cache.
func (p *plugin) close(ctx context.Context) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	beforeClose := p.beforeClose
	containers := make([]*container, 0, len(p.containers))
	for c := range p.containers {
		containers = append(containers, c)
	}
	p.mu.Unlock()

	var errs []error
	if beforeClose != nil {
		errs = append(errs, beforeClose(ctx))
	}
	for _, c := range containers {
		errs = append(errs, c.close(ctx))
	}
	errs = append(errs, p.net.close(ctx))
	if p.toolCache != "" {
		p.h.removeDir(p.toolCache)
	}
	p.h.untrack(p)
	return errors.Join(errs...)
}

// toolCacheDir is the plugin's `/container-cache`, made on first use.
func (p *plugin) toolCacheDir() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return "", ErrClosed
	}
	if p.toolCache == "" {
		dir, err := p.h.mkdirShared("cache-")
		if err != nil {
			return "", err
		}
		p.toolCache = dir
	}
	return p.toolCache, nil
}

// removeDir removes a scratch or cache dir. Files a container made as another user may not be removable, which is
// logged rather than failing a close.
func (h *Host) removeDir(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		h.logger.Warn("couldn't remove a scratch dir", slog.String("dir", dir), slog.String("error", err.Error()))
	}
}

// Ecosystem is a loaded ecosystem plugin: its sandbox & session, & its notes plugins. Start a container on each
// workspace it works on.
type Ecosystem struct {
	p     *plugin
	notes *notesPlugins
}

// LoadEcosystem loads an ecosystem plugin: it makes its sandbox, starting the proxy & opening a session on it when the
// plugin needs one, & resolves its config. Nothing of the plugin runs until a container is started.
func (h *Host) LoadEcosystem(ctx context.Context, spec PluginSpec) (*Ecosystem, error) {
	p, err := h.load(ctx, spec, roleEcosystem)
	if err != nil {
		return nil, err
	}
	notes := newNotesPlugins(p)
	p.mu.Lock()
	closed := p.closed
	p.beforeClose = notes.close
	p.mu.Unlock()
	if closed { // The host was closed as it loaded.
		return nil, ErrClosed
	}
	return &Ecosystem{p: p, notes: notes}, nil
}

// Name is the plugin's name.
func (e *Ecosystem) Name() string { return e.p.spec.Name }

// Start starts a container of the plugin on ws, & returns once it is running. A container started read-only serves
// discovery & lookups. Each update needs a fresh container, on a writable worktree.
func (e *Ecosystem) Start(ctx context.Context, ws Workspace) (*EcosystemContainer, error) {
	c, err := e.p.start(ctx, &ws)
	if err != nil {
		return nil, err
	}
	return &EcosystemContainer{c}, nil
}

// Notes is the started notes plugin the ecosystem's image declares as `dev.doup.notes.<name>`: an
// *UnknownNotesPluginError when it declares none, & an *InvalidNotesPluginError when its value isn't an image pinned by
// digest, nor a local image ID. It runs the ecosystem's config, secrets & network, in a sandbox & session of its own,
// & is named `<ecosystem>/<name>`. It is loaded & started on first use, apart from the caller's ctx, which only stops
// the caller waiting, & its result, or failure, is shared by every later call until the ecosystem is closed.
func (e *Ecosystem) Notes(ctx context.Context, name string) (*NotesContainer, error) {
	if e.p.spec.Script != nil {
		// A script has no image, so no labels to declare notes plugins with.
		return nil, &UnknownNotesPluginError{Ecosystem: e.p.spec.Name, Name: name, Script: true}
	}
	return e.notes.get(ctx, name)
}

// Close closes the plugin's notes plugins, then its containers, its session & its sandbox. Later calls fail with
// ErrClosed. Closing the host does the same.
func (e *Ecosystem) Close(ctx context.Context) error { return e.p.close(ctx) }

// Platform is a loaded platform plugin: its sandbox & session.
type Platform struct{ p *plugin }

// LoadPlatform loads a platform plugin, as LoadEcosystem does an ecosystem plugin.
func (h *Host) LoadPlatform(ctx context.Context, spec PluginSpec) (*Platform, error) {
	p, err := h.load(ctx, spec, rolePlatform)
	if err != nil {
		return nil, err
	}
	return &Platform{p}, nil
}

// Name is the plugin's name.
func (p *Platform) Name() string { return p.p.spec.Name }

// Start starts a container of the plugin, without any workspace, & returns once it is running.
func (p *Platform) Start(ctx context.Context) (*PlatformContainer, error) {
	c, err := p.p.start(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &PlatformContainer{c}, nil
}

// Close closes the plugin's containers, its session & its sandbox. Later calls fail with ErrClosed.
func (p *Platform) Close(ctx context.Context) error { return p.p.close(ctx) }
