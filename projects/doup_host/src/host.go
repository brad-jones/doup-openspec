package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupopenrpc "github.com/brad-jones/doup-openspec/projects/doup_openrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// DefaultVersion is the host's version when Options.Version is empty: the tag of the locally built proxy image.
const DefaultVersion = "0.0.0-dev"

// DefaultProxyRepository is where the official proxy image lives, tagged with the doup version.
const DefaultProxyRepository = "ghcr.io/brad-jones/doup-openspec/proxy"

// proxyDigest is the digest of the official proxy image this doup was built to run, set by the release build with
// `-ldflags "-X github.com/brad-jones/doup-openspec/projects/doup_host/src.proxyDigest=sha256:..."`. A build without
// one, eg: a development build, runs the image tagged with its version instead.
var proxyDigest string

// Options configure a Host. Only Runtime is required.
type Options struct {
	// Runtime runs every container. It is owned by the caller, who closes it after the host.
	Runtime *doupsandbox.Runtime
	// Bot is the merged bot config: its secrets, network rules & proxy. An empty config when nil.
	Bot *doupconfig.DoupBotConfigFile
	// Version is the host's version, answered to `host.version` & the default proxy image's tag. DefaultVersion when
	// empty.
	Version string
	// CacheDir is the proxy's response cache, kept between runs. `<os.UserCacheDir()>/doup/proxy` when empty.
	CacheDir string
	// TempDir is where the host's private dir, holding every scratch & tool cache dir, is made. os.TempDir() when
	// empty. Docker Desktop must share it.
	TempDir string
	// IDToken returns an OIDC ID token issued for audience, for the proxy's OIDC secrets. GitHub Actions' when nil.
	// Only the type of an error it returns is logged, as its message might hold a token.
	IDToken func(ctx context.Context, audience string) (string, error)
	// Logger gets the logs of the host, its plugins & the proxy. Discarded when nil.
	Logger *slog.Logger
}

// Host turns config into running plugins: it starts the proxy on demand, loads plugins into sandboxes & sessions of
// their own, & starts their containers. It is safe for concurrent use. Close it after its plugins.
type Host struct {
	opts   Options
	bot    *doupconfig.DoupBotConfigFile
	logger *slog.Logger
	// builtinIDToken is set when opts.IDToken is GitHub Actions', whose errors never hold a token, so may be logged.
	builtinIDToken bool
	// dir is the host's private dir (0700), holding every scratch & tool cache dir.
	dir string
	// methods are the methods of each role's document, to check plugins' answers against.
	methods map[role]map[string]*doupopenrpc.Method

	proxy proxyState
	// sessions maps a proxy session's ID to its plugin's name.
	sessions sync.Map

	mu      sync.Mutex
	closed  bool
	plugins map[*plugin]struct{}
}

// role is a plugin's role.
type role string

const (
	roleEcosystem role = "ecosystem"
	rolePlatform  role = "platform"
	roleNotes     role = "notes"
)

// New makes a host. Nothing is started until a plugin is loaded.
func New(_ context.Context, opts Options) (*Host, error) {
	if opts.Runtime == nil {
		return nil, errors.New("doup host: a Runtime is required")
	}
	if opts.Bot == nil {
		opts.Bot = &doupconfig.DoupBotConfigFile{}
	}
	if opts.Version == "" {
		opts.Version = DefaultVersion
	}
	if opts.CacheDir == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return nil, fmt.Errorf("doup host: no cache dir for the proxy, set Options.CacheDir: %w", err)
		}
		opts.CacheDir = filepath.Join(dir, "doup", "proxy")
	}
	if opts.TempDir == "" {
		opts.TempDir = os.TempDir()
	}
	builtinIDToken := opts.IDToken == nil
	if builtinIDToken {
		opts.IDToken = GitHubActionsIDToken(nil)
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}

	methods, err := loadMethods()
	if err != nil {
		return nil, err
	}

	// MkdirTemp makes it 0700, so no other user on the machine can reach the dirs inside it.
	dir, err := os.MkdirTemp(opts.TempDir, "doup-host-")
	if err != nil {
		return nil, fmt.Errorf("doup host: making its private dir: %w", err)
	}
	return &Host{
		opts: opts, bot: opts.Bot, logger: opts.Logger, builtinIDToken: builtinIDToken, dir: dir, methods: methods,
		plugins: map[*plugin]struct{}{},
	}, nil
}

// loadMethods loads every plugin interface's exports, to check plugins' answers against.
func loadMethods() (map[role]map[string]*doupopenrpc.Method, error) {
	methods := map[role]map[string]*doupopenrpc.Method{}
	for r, documentJSON := range map[role]string{
		roleEcosystem: doupplugin.EcosystemDocumentJSON, rolePlatform: doupplugin.PlatformDocumentJSON,
		roleNotes: doupplugin.NotesDocumentJSON,
	} {
		doc, err := doupopenrpc.Parse([]byte(documentJSON), doupopenrpc.JSON, string(r)+".openrpc.json")
		if err != nil {
			return nil, fmt.Errorf("doup host: loading the %s interface: %w", r, err)
		}
		methods[r] = map[string]*doupopenrpc.Method{}
		for _, m := range doc.Exports() {
			methods[r][m.Name] = m
		}
	}

	return methods, nil
}

// Close closes every plugin still open, then the proxy, & removes the host's private dir. Later calls fail with
// ErrClosed. It is safe to call more than once.
func (h *Host) Close(ctx context.Context) error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	plugins := make([]*plugin, 0, len(h.plugins))
	for p := range h.plugins {
		plugins = append(plugins, p)
	}
	h.mu.Unlock()

	var errs []error
	for _, p := range plugins {
		errs = append(errs, p.close(ctx))
	}
	errs = append(errs, h.closeProxy(ctx))
	if err := os.RemoveAll(h.dir); err != nil {
		errs = append(errs, fmt.Errorf("doup host: removing its private dir: %w", err))
	}
	return errors.Join(errs...)
}

// track adds p to the host's open plugins, failing once the host is closed.
func (h *Host) track(p *plugin) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return ErrClosed
	}
	h.plugins[p] = struct{}{}
	return nil
}

func (h *Host) untrack(p *plugin) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.plugins, p)
}

func (h *Host) isClosed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed
}

// mkdirShared makes a dir in the host's private dir that any user can use: plugins & their tools run as the
// workspace's owner, who may not be the user doup runs as. Containers reach it through its own bind mount, so they
// never traverse the private dir.
func (h *Host) mkdirShared(prefix string) (string, error) {
	dir, err := os.MkdirTemp(h.dir, prefix)
	if err != nil {
		return "", err
	}
	//nolint:gosec // Shared on purpose, see above: only the containers it is mounted into can reach it.
	if err := os.Chmod(dir, 0o777); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}
