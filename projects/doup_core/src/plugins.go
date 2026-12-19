package src

import (
	"context"
	"errors"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// PluginLoader loads a repo's plugins. The default runs them through doup_host. Tests, or anything embedding doup,
// may give their own in Options.Plugins.
type PluginLoader interface {
	// LoadPlatform loads a repo config's platform plugin, pinned by its lock file.
	LoadPlatform(ctx context.Context, plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile) (Platform, error)
	// LoadEcosystem loads one of a repo config's ecosystem plugins, pinned by its lock file.
	LoadEcosystem(ctx context.Context, plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile,
	) (Ecosystem, error)
}

// Platform is a loaded platform plugin.
type Platform interface {
	// Digest is the digest of the image it runs, eg: `sha256:...`, for fingerprints.
	Digest() string
	// Start starts a container of it, without any workspace.
	Start(ctx context.Context) (PlatformContainer, error)
	// Close closes it & every container it started.
	Close(ctx context.Context) error
}

// Workspace is the dir an ecosystem container works on, & who is told of its tools, see doup_host.
type Workspace = douphost.Workspace

// ContainerObserver is told of a writable container's tool runs & plugin messages, see doup_host.
type ContainerObserver = douphost.ContainerObserver

// ToolObserver is told of one tool run's output & end, see doup_host.
type ToolObserver = douphost.ToolObserver

// Ecosystem is a loaded ecosystem plugin.
type Ecosystem interface {
	// Digest is the digest of the image it runs, eg: `sha256:...`, for fingerprints.
	Digest() string
	// Start starts a container of it on the workspace, read-only or writable. A writable one's tools & plugin messages
	// are told to the workspace's observer, if it has one.
	Start(ctx context.Context, ws Workspace) (EcosystemContainer, error)
	// Close closes it & every container it started.
	Close(ctx context.Context) error
}

// EcosystemContainer is a running ecosystem plugin, see doup_plugin's ecosystem interface.
type EcosystemContainer interface {
	DiscoverDeps(ctx context.Context) ([]doupplugin.Dependency, error)
	LookupVersions(ctx context.Context, dep doupplugin.Dependency) (*doupplugin.Versions, error)
	FetchReleaseNotes(ctx context.Context, dep doupplugin.Dependency, to string) ([]doupplugin.ReleaseNote, error)
	ApplyUpdates(ctx context.Context, dep doupplugin.Dependency, to string) error
	Close(ctx context.Context) error
}

// PlatformContainer is a running platform plugin, see doup_plugin's platform interface. InspectBranches may fail as
// unsupported (doupplugin.ErrUnsupported), as it is optional.
type PlatformContainer interface {
	CreatePr(ctx context.Context, headBranch string, content doupplugin.PullRequestContent,
	) (doupplugin.PullRequest, error)
	UpdatePr(ctx context.Context, number int64, content doupplugin.PullRequestContent) (doupplugin.PullRequest, error)
	ClosePr(ctx context.Context, number int64, comment *string) (doupplugin.PullRequest, error)
	ListOpenPrs(ctx context.Context, headBranchPrefix string) ([]doupplugin.PullRequest, error)
	ListClosedPrs(ctx context.Context, headBranches []string) ([]doupplugin.PullRequest, error)
	InspectBranches(ctx context.Context, headBranchPrefix string) (doupplugin.RemoteBranches, error)
	Close(ctx context.Context) error
}

// isUnsupported is whether err says a plugin doesn't implement a method.
func isUnsupported(err error) bool {
	return douphost.IsUnsupported(err) || errors.Is(err, doupplugin.ErrUnsupported)
}

// resolveFunc turns a repo config's plugin into what doup_host loads.
type resolveFunc func(ctx context.Context, plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile,
) (douphost.PluginSpec, error)

// chooseResolve is unlocked when unlocked local images are allowed, otherwise douphost.Resolve, which only runs what
// was locked.
func chooseResolve(allowUnlocked bool, unlocked resolveFunc) resolveFunc {
	if allowUnlocked {
		return unlocked
	}
	return func(_ context.Context, plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile,
	) (douphost.PluginSpec, error) {
		return douphost.Resolve(plugin, lock)
	}
}

// proxyResolveFunc turns the bot config's proxy image into what the proxy runs.
type proxyResolveFunc func(ctx context.Context, image string, lock *doupconfig.DoupLockFile) (string, error)

// chooseResolveProxy is unlocked when unlocked local images are allowed, otherwise douphost.ResolveProxy, which only
// runs what was locked.
func chooseResolveProxy(allowUnlocked bool, unlocked proxyResolveFunc) proxyResolveFunc {
	if allowUnlocked {
		return unlocked
	}
	return func(_ context.Context, image string, lock *doupconfig.DoupLockFile) (string, error) {
		return douphost.ResolveProxy(image, lock)
	}
}

// hostLoader is the default PluginLoader, running plugins through one doup_host Host.
type hostLoader struct {
	host         *douphost.Host
	bot          *doupconfig.DoupBotConfigFile
	resolve      resolveFunc
	resolveProxy proxyResolveFunc
}

func newHostLoader(host *douphost.Host, bot *doupconfig.DoupBotConfigFile, allowUnlocked bool) *hostLoader {
	return &hostLoader{
		host: host, bot: bot,
		resolve:      chooseResolve(allowUnlocked, host.ResolveUnlocked),
		resolveProxy: chooseResolveProxy(allowUnlocked, host.ResolveProxyUnlocked),
	}
}

// resolveSpec resolves a plugin & the proxy image it would start the proxy with, both as its repo's lock file pins
// them. A plugin that never reaches the proxy, as it has no network or the proxy is disabled, needs no proxy locked.
func (l *hostLoader) resolveSpec(ctx context.Context, plugin *doupconfig.DoupRepoPlugin,
	lock *doupconfig.DoupLockFile,
) (douphost.PluginSpec, error) {
	spec, err := l.resolve(ctx, plugin, lock)
	if err != nil {
		return spec, err
	}
	if l.bot.Proxy.Disabled || (spec.Network != nil && spec.Network.Disabled) {
		return spec, nil
	}
	spec.ProxyImage, err = l.resolveProxy(ctx, l.bot.Proxy.Image, lock)
	return spec, err
}

func (l *hostLoader) LoadPlatform(ctx context.Context, plugin *doupconfig.DoupRepoPlugin,
	lock *doupconfig.DoupLockFile,
) (Platform, error) {
	spec, err := l.resolveSpec(ctx, plugin, lock)
	if err != nil {
		return nil, err
	}
	p, err := l.host.LoadPlatform(ctx, spec)
	if err != nil {
		return nil, err
	}
	return &hostPlatform{p: p, digest: spec.Digest}, nil
}

func (l *hostLoader) LoadEcosystem(ctx context.Context, plugin *doupconfig.DoupRepoPlugin,
	lock *doupconfig.DoupLockFile,
) (Ecosystem, error) {
	spec, err := l.resolveSpec(ctx, plugin, lock)
	if err != nil {
		return nil, err
	}
	e, err := l.host.LoadEcosystem(ctx, spec)
	if err != nil {
		return nil, err
	}
	return &hostEcosystem{e: e, digest: spec.Digest}, nil
}

type hostPlatform struct {
	p      *douphost.Platform
	digest string
}

func (p *hostPlatform) Digest() string { return p.digest }

func (p *hostPlatform) Start(ctx context.Context) (PlatformContainer, error) {
	c, err := p.p.Start(ctx)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (p *hostPlatform) Close(ctx context.Context) error { return p.p.Close(ctx) }

type hostEcosystem struct {
	e      *douphost.Ecosystem
	digest string
}

func (e *hostEcosystem) Digest() string { return e.digest }

func (e *hostEcosystem) Start(ctx context.Context, ws Workspace) (EcosystemContainer, error) {
	c, err := e.e.Start(ctx, ws)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (e *hostEcosystem) Close(ctx context.Context) error { return e.e.Close(ctx) }
