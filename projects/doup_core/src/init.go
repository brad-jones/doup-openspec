package src

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
)

// InitConfigName is the repo config Init writes, at the repo's root.
const InitConfigName = "doup.yaml"

// initOtherConfigNames are the other names a repo config may have, removed at the root when Init writes its own.
var initOtherConfigNames = []string{"doup.json", "doup.yml"}

// InitDiscovery is what DiscoverInit found about a checked out repo. Every path other than Root is relative to Root,
// with `/`.
type InitDiscovery struct {
	// Root is the top of the working tree.
	Root string
	// Origin is the URL of the `origin` remote without any password, "" when there's none.
	Origin string
	// Location is the origin's host & path, nil when there's no origin or it has no host, eg: a local path.
	Location *doupgit.RemoteLocation
	// Platform is the official platform detected from the origin's host, nil for none.
	Platform *PlatformInfo
	// Ecosystems are the official ecosystems whose manifests git sees in the working tree, in catalog order.
	Ecosystems []DetectedEcosystem
	// ExistingConfig is the repo config already at the root, eg: `doup.json`, "" when there's none.
	ExistingConfig string
}

// DiscoverInit finds the repo checked out at, or above, dir (the current dir when empty): its root, origin, platform,
// ecosystems & existing config. A repo without an origin is still discovered. It changes nothing, & fails with a
// doupgit.NotARepoError outside a working tree.
func DiscoverInit(ctx context.Context, dir string) (_ *InitDiscovery, err error) {
	ctx, end := startSpan(ctx, "discover_init")
	defer end(&err)
	dir = orDefault(dir, ".")
	discovery := &InitDiscovery{}
	local, err := doupgit.DiscoverLocal(ctx, dir)
	var noOrigin *doupgit.NoOriginError
	switch {
	case errors.As(err, &noOrigin):
		discovery.Root = noOrigin.Path
	case err != nil:
		return nil, err
	default:
		discovery.Root, discovery.Origin = local.Root, doupgit.RedactURL(local.Origin)
		if location, ok := doupgit.ParseRemoteLocation(local.Origin); ok {
			discovery.Location = &location
		}
	}
	discovery.Platform = DetectPlatform(discovery.Location)

	files, err := doupgit.ListFiles(ctx, discovery.Root)
	if err != nil {
		return nil, err
	}
	discovery.Ecosystems = DetectEcosystems(files)

	existing, err := doupconfig.LocateFile[doupconfig.DoupRepoConfigFile](discovery.Root)
	if err != nil {
		return nil, err
	}
	if existing != "" && filepath.Dir(existing) == filepath.Clean(discovery.Root) {
		discovery.ExistingConfig = filepath.Base(existing)
	}
	return discovery, nil
}

// IsRelease reports whether version is a released doup version, eg: `0.2.0` but not `0.0.0-dev`, `0.2.0-rc.1`,
// `v0.2.0` or `dev`.
func IsRelease(version string) bool {
	return doupconfig.IsExactVersion(version) && anyRelease.Matches(version)
}

// InitPlan is how a repo is set up.
type InitPlan struct {
	// Platform is the platform & its settings, eg: GitHubSettings.
	Platform InitPlatform
	// Ecosystems are the short names of the official ecosystems to keep up to date, eg: `go`. At least one.
	Ecosystems []string
}

// InitOptions configure setting up a repo.
type InitOptions struct {
	// Discovery is the repo to set up, from DiscoverInit.
	Discovery *InitDiscovery
	Plan      InitPlan
	// Version is the doup release the config's `$schema` & any CI files are pinned to, eg: `0.2.0`, see IsRelease.
	Version string
	// Registry lists tags & resolves digests. A new client, with the docker config's credentials, when nil.
	Registry *doupregistry.Client
	// Logger gets the registry's debug logs & warnings. Discarded when nil.
	Logger *slog.Logger
}

// InitReport is what setting up a repo did. Every path is relative to the repo's root, with `/`.
type InitReport struct {
	// ConfigPath is the repo config written, `doup.yaml`.
	ConfigPath string
	// Removed are the files removed: other repo configs, eg: `doup.json`, & a `.github/workflows/doup.yml`.
	Removed []string
	// Plugins are the `use` of every plugin, the platform first, eg: `github@^0.1.1`.
	Plugins []string
	// CIFiles are the CI files written, eg: `.github/workflows/doup.yaml`.
	CIFiles []string
	// Lock is the report of locking the config. Its Path is `doup.lock`, & Written is whether it changed.
	Lock *LockReport
}

var (
	// ErrNoInitPlatform is returned by Init for a plan without a platform.
	ErrNoInitPlatform = errors.New("a platform is needed to set up a repo")
	// ErrNoInitEcosystems is returned by Init for a plan without ecosystems.
	ErrNoInitEcosystems = errors.New("at least one ecosystem is needed to set up a repo")
	// ErrNoInitDiscovery is returned by Init without a discovery.
	ErrNoInitDiscovery = errors.New("the repo to set up was not discovered")
)

// UnknownEcosystemError is returned by Init for an ecosystem the official catalog doesn't have.
type UnknownEcosystemError struct {
	Name string
}

func (e *UnknownEcosystemError) Error() string {
	names := make([]string, len(Ecosystems))
	for i, info := range Ecosystems {
		names[i] = info.Name
	}
	return fmt.Sprintf("%q is not an official ecosystem, the official ecosystems are: %s", e.Name,
		strings.Join(names, ", "))
}

// NotAReleaseError is returned by Init for a Version that isn't a released doup version, see IsRelease.
type NotAReleaseError struct {
	Version string
}

func (e *NotAReleaseError) Error() string {
	return fmt.Sprintf("%q is not a released doup version to pin to, eg: 0.2.0", e.Version)
}

// UnreadableLockError is returned by Init when the repo's existing lock file can't be read.
type UnreadableLockError struct {
	// Path is relative to the repo's root, `doup.lock`.
	Path string
	Err  error
}

func (e *UnreadableLockError) Error() string {
	return fmt.Sprintf("%s can't be read, remove it & try again: %v", e.Path, e.Err)
}

func (e *UnreadableLockError) Unwrap() error { return e.Err }

// InitWriteError is returned by Init when writing a file fails after others were already written or removed.
type InitWriteError struct {
	// Written & Removed are the files already written & removed, relative to the repo's root.
	Written []string
	Removed []string
	// Path is the file that failed, relative to the repo's root.
	Path string
	// Remove is whether removing Path failed, rather than writing it.
	Remove bool
	Err    error
}

func (e *InitWriteError) Error() string {
	var done []string
	if len(e.Written) > 0 {
		done = append(done, "wrote "+strings.Join(e.Written, ", "))
	}
	if len(e.Removed) > 0 {
		done = append(done, "removed "+strings.Join(e.Removed, ", "))
	}
	op := "write"
	if e.Remove {
		op = "remove"
	}
	msg := fmt.Sprintf("%s but failed to %s %s", strings.Join(done, " & "), op, e.Path)
	if e.Path == doupconfig.LockFileName {
		msg += ", `doup lock` retries"
	}
	return fmt.Sprintf("%s: %v", msg, e.Err)
}

func (e *InitWriteError) Unwrap() error { return e.Err }

// errInitBug wraps a failure that can only be a bug in setting up a repo, eg: rendering a config that doesn't load.
var errInitBug = errors.New("this is a bug in doup, please report it")

// Init sets up the discovered repo as planned: it pins the platform & every ecosystem to a caret range on its highest
// release (as Add does), renders the repo config & any CI files, & locks the config, all before writing anything, so
// any failure, or ctx being done by then, leaves the repo as it was. Only then does it write `doup.yaml`, remove any
// other repo config at the root, write the CI files & write `doup.lock`, in that order, without stopping half way.
func Init(ctx context.Context, opts InitOptions) (report *InitReport, err error) {
	ctx, end := startSpan(ctx, "init")
	defer end(&err)
	plan, err := planInit(ctx, opts)
	if err != nil {
		return nil, err
	}
	return plan.write(ctx)
}

// initWork is a repo's setup, worked out but not yet written.
type initWork struct {
	root   string
	config []byte
	ci     []ciFile
	lock   *lockPlan
	report *InitReport
}

// planInit checks the plan & works out every file, writing nothing.
func planInit(ctx context.Context, opts InitOptions) (*initWork, error) {
	if opts.Discovery == nil {
		return nil, ErrNoInitDiscovery
	}
	ecosystems, err := checkInitPlan(opts.Plan)
	if err != nil {
		return nil, err
	}
	if !IsRelease(opts.Version) {
		return nil, &NotAReleaseError{Version: opts.Version}
	}
	platform := opts.Plan.Platform
	root := opts.Discovery.Root

	// An unreadable lock may hold pins the user wants to see first, so it is never replaced.
	lockPath := filepath.Join(root, doupconfig.LockFileName)
	if _, err := doupconfig.LoadLock(lockPath); err != nil {
		return nil, &UnreadableLockError{Path: doupconfig.LockFileName, Err: err}
	}

	// Every plugin is pinned to its highest release, the platform first.
	entries := make([]*addEntry, 0, len(ecosystems)+1)
	for i, name := range append([]string{platform.Info().Name}, ecosystems...) {
		role := doupconfig.RoleEcosystem
		if i == 0 {
			role = doupconfig.RolePlatform
		}
		ref, err := doupconfig.ParsePluginRef(name, role)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errInitBug, err)
		}
		entries = append(entries, &addEntry{name: ref.Name(), use: ref.Use, ref: ref})
	}
	registry := opts.Registry
	if registry == nil {
		registry = doupregistry.New(doupregistry.Options{Logger: discardLogger(opts.Logger)})
	}
	if err := pinUnversioned(ctx, registry, entries); err != nil {
		return nil, err
	}
	uses := make([]string, len(entries))
	for i, entry := range entries {
		uses[i] = entry.use
	}

	text := renderRepoConfig(opts.Version, platform, uses[0], uses[1:])
	config, err := doupconfig.FromYAML[doupconfig.DoupRepoConfigFile](text)
	if err != nil {
		return nil, fmt.Errorf("%w: the config it renders doesn't load: %w", errInitBug, err)
	}

	// The bot config isn't known yet, so the proxy is the official image.
	lock, err := planLock(ctx, config, lockPath, LockOptions{
		Bot: &doupconfig.DoupBotConfigFile{}, Registry: registry, Logger: opts.Logger,
	})
	if err != nil {
		return nil, err
	}

	ci := platform.ciFiles(opts.Version)
	report := &InitReport{ConfigPath: InitConfigName, Plugins: uses, Lock: lock.report}
	for _, file := range ci {
		report.CIFiles = append(report.CIFiles, file.path)
	}
	return &initWork{root: root, config: text, ci: ci, lock: lock, report: report}, nil
}

// checkInitPlan checks plan has a platform & at least one ecosystem, each in the catalog, & returns its ecosystems
// de-duplicated.
func checkInitPlan(plan InitPlan) ([]string, error) {
	if plan.Platform == nil {
		return nil, ErrNoInitPlatform
	}
	if validator, ok := plan.Platform.(interface{ validate() error }); ok {
		if err := validator.validate(); err != nil {
			return nil, err
		}
	}
	var ecosystems []string
	for _, name := range plan.Ecosystems {
		if _, ok := findEcosystem(name); !ok {
			return nil, &UnknownEcosystemError{Name: name}
		}
		if !slices.Contains(ecosystems, name) {
			ecosystems = append(ecosystems, name)
		}
	}
	if len(ecosystems) == 0 {
		return nil, ErrNoInitEcosystems
	}
	return ecosystems, nil
}

// write writes the planned files, unless ctx is already done, in which case nothing is written. Once writing has
// started ctx isn't checked again, so a cancellation never stops it half way.
func (w *initWork) write(ctx context.Context) (*InitReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	report := w.report
	var written []string
	fail := func(path string, remove bool, err error) error {
		return &InitWriteError{Written: written, Removed: report.Removed, Path: path, Remove: remove, Err: err}
	}
	remove := func(name string) error {
		err := os.Remove(filepath.Join(w.root, filepath.FromSlash(name)))
		switch {
		case err == nil:
			report.Removed = append(report.Removed, name)
		case !errors.Is(err, os.ErrNotExist):
			return fail(name, true, err)
		}
		return nil
	}

	if err := os.WriteFile(filepath.Join(w.root, InitConfigName), w.config, 0o644); err != nil {
		return nil, fail(InitConfigName, false, err)
	}
	written = append(written, InitConfigName)
	for _, name := range initOtherConfigNames {
		if err := remove(name); err != nil {
			return nil, err
		}
	}
	for _, file := range w.ci {
		full := filepath.Join(w.root, filepath.FromSlash(file.path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return nil, fail(file.path, false, err)
		}
		if err := os.WriteFile(full, []byte(file.contents), 0o644); err != nil {
			return nil, fail(file.path, false, err)
		}
		written = append(written, file.path)
		for _, name := range file.replaces {
			if err := remove(name); err != nil {
				return nil, err
			}
		}
	}
	if err := w.lock.write(); err != nil {
		return nil, fail(doupconfig.LockFileName, false, err)
	}
	report.Lock.Path = doupconfig.LockFileName
	return report, nil
}

// renderRepoConfig is the repo config, in the layout Init writes, with its comments.
func renderRepoConfig(version string, platform InitPlatform, platformUse string, ecosystemUses []string) []byte {
	var b bytes.Buffer
	b.WriteString("# The doup config of this repo, see https://github.com/" + actionRepository + "\n")
	fmt.Fprintf(&b, "$schema: %s\n", yamlScalar(repoSchemaURL(version)))
	if shared := platform.sharedWith(); len(shared) > 0 {
		b.WriteString("\n# Shared with every plugin. Secrets are referenced as ${secret:NAME}, plugins only ever see a " +
			"placeholder.\nwith:\n")
		writeWith(&b, "  ", shared)
	}
	b.WriteString("\n# Where doup opens pull requests with the updates it finds.\nplatform:\n")
	fmt.Fprintf(&b, "  use: %s\n", yamlScalar(platformUse))
	if with := platform.with(); len(with) > 0 {
		b.WriteString("  with:\n")
		writeWith(&b, "    ", with)
	}
	b.WriteString("\n# The kinds of dependencies doup keeps up to date, `doup add` & `doup remove` change them.\n" +
		"ecosystems:\n")
	for _, use := range ecosystemUses {
		fmt.Fprintf(&b, "  - use: %s\n", yamlScalar(use))
	}
	return b.Bytes()
}

func writeWith(b *bytes.Buffer, indent string, entries []withEntry) {
	for _, entry := range entries {
		fmt.Fprintf(b, "%s%s: %s\n", indent, entry.key, yamlScalar(entry.value))
	}
}

// repoSchemaURL is the repo config's JSON schema at a doup release, which every release tag holds.
func repoSchemaURL(version string) string {
	return "https://raw.githubusercontent.com/" + actionRepository + "/v" + version +
		"/" + path.Join("projects/doup_config/src/schemas", "repo.schema.json")
}

// yamlBooleansAndNulls are the plain scalars YAML 1.1 reads as a boolean or null, rather than a string.
var yamlBooleansAndNulls = []string{"y", "yes", "n", "no", "true", "false", "on", "off", "null"}

// yamlScalar is value as a YAML scalar that reads back as the same string: as is when it is plain enough, ie: only
// letters, digits & `_ . / @ : $ { } + - ^`, starting with a letter or `$`, not ending in `:` & not a YAML 1.1 boolean
// or null, & otherwise as a JSON string, which YAML reads the same.
func yamlScalar(value string) string {
	if plainYAML(value) {
		return value
	}
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return strings.TrimSuffix(b.String(), "\n")
}

func plainYAML(value string) bool {
	if value == "" || strings.HasSuffix(value, ":") || slices.Contains(yamlBooleansAndNulls, strings.ToLower(value)) {
		return false
	}
	if first := rune(value[0]); first != '$' && !isASCIILetter(first) {
		return false
	}
	for _, c := range value {
		if !isASCIIAlphanumeric(c) && !strings.ContainsRune("_./@:${}+-^", c) {
			return false
		}
	}
	return true
}

func isASCIILetter(c rune) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
