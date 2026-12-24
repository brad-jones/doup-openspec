package tests

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// world is what the fake plugins share, so a test can script them & see what they did. Every repo's ecosystem plugin
// reads its dependencies from `deps/<plugin>.txt` (a `name version` per line) in its workspace, & every repo's
// platform keeps its pull requests in memory, per remote, finding branches on the bare remote its `with` names.
type world struct {
	mu sync.Mutex

	// versions are each dependency's new versions, by name. A dependency without any is up to date.
	versions map[string]*doupplugin.Versions
	// lookupErr fails the lookup of a dependency, by name.
	lookupErr map[string]error
	// beforeLookup runs as a dependency's versions are looked up, & may block or fail it.
	beforeLookup func(ctx context.Context, dep string) error
	// loadErr fails loading a plugin, by plugin name.
	loadErr map[string]error
	// discoverErr fails an ecosystem's discovery, by plugin name.
	discoverErr map[string]error
	// notes are each dependency's release notes, by name.
	notes map[string][]doupplugin.EcosystemReleaseNote
	// notesErr fails every release notes lookup.
	notesErr error
	// sources are where each dependency's notes without a body are, by dependency name. A dependency without any has
	// none, & one in noResolve fails as unsupported.
	sources map[string][]doupplugin.ReleaseSource
	// noResolve makes resolveSources unsupported, & resolveErr fails it.
	noResolve  bool
	resolveErr error
	// notesPlugins are the notes plugins each ecosystem's image declares, by name: each returns the notes its map
	// holds for the versions it is asked for, or fails with its err. Asking for any other name fails.
	notesPlugins map[string]*fakeNotesPlugin
	// resolved records each resolveSources call, & notesCalls each notes plugin call, as `<plugin> <versions>`.
	resolved   []string
	notesCalls []string
	// notesStarts counts each notes plugin started, by name.
	notesStarts map[string]int
	// noChange makes applying an update change nothing, & noChangeFor applying an update of one of its dependencies.
	noChange    bool
	noChangeFor map[string]bool
	// beforeApply runs as an update is applied, before anything is written, & may fail or block it.
	beforeApply func(ctx context.Context, dep, to string) error
	// applyTools reports the tools an update's plugin runs to its container's observer. When nil, it runs one tool,
	// `fake apply <dep>@<to>`, that writes `applying <dep>` & exits with code 0.
	applyTools func(o doupcore.ContainerObserver, dep, to string)
	// inspect answers branch inspection, nil for unsupported.
	inspect func() (doupplugin.RemoteBranches, error)
	// closeErr fails closing a pull request.
	closeErr error
	// updateErr fails updating a pull request.
	updateErr error
	// listNewErr fails listing the pull requests created this hour.
	listNewErr error
	// beforeCreate runs before a pull request is created.
	beforeCreate func(branch string)

	// prBase is where pull requests' URLs are, eg: `http://127.0.0.1:1234/origin` for `.../origin/pull/<n>`, so a
	// rebase's URL can match its repo's origin. `https://example.com/<dir>` when empty.
	prBase string
	// prs are every pull request, by remote.
	prs    map[string][]*fakePR
	number int64

	// platformLoads & ecosystemLoads record each plugin loaded, with its merged `with`.
	platformLoads  []loaded
	ecosystemLoads []loaded
	// starts records each ecosystem container started.
	starts []start
	// applying is how many updates are being applied now, & maxApplying the most ever at once.
	applying, maxApplying int
	// overlap, when set, holds each update being applied until that many have applied at once (or 10s pass), so a
	// test of concurrency doesn't depend on how long it takes to start each update.
	overlap int
	// applied are the updates applied, as `dep@version`.
	applied []string
	// notesFetched counts release notes lookups, by dependency.
	notesFetched map[string]int
}

type loaded struct {
	Name string
	With map[string]any
}

type start struct {
	Plugin   string
	Dir      string
	ReadOnly bool
}

// fakePR is a pull request on the fake platform.
type fakePR struct {
	doupplugin.PullRequest
	Title, Body string
	Open        bool
	Merged      bool
	Comments    []string
}

func newWorld() *world {
	return &world{
		versions:     map[string]*doupplugin.Versions{},
		lookupErr:    map[string]error{},
		loadErr:      map[string]error{},
		discoverErr:  map[string]error{},
		notes:        map[string][]doupplugin.EcosystemReleaseNote{},
		prs:          map[string][]*fakePR{},
		notesFetched: map[string]int{},
		sources:      map[string][]doupplugin.ReleaseSource{},
		notesPlugins: map[string]*fakeNotesPlugin{},
		notesStarts:  map[string]int{},
	}
}

// fakeNotesPlugin is a notes plugin, answering with the notes it holds, by version.
type fakeNotesPlugin struct {
	notes map[string]doupplugin.NotesReleaseNote
	// extra are returned whatever it is asked for.
	extra []doupplugin.NotesReleaseNote
	err   error
}

type fakeNotesContainer struct {
	w    *world
	name string
}

func (n *fakeNotesContainer) FetchReleaseNotes(_ context.Context, _ map[string]any, versions []string,
) ([]doupplugin.NotesReleaseNote, error) {
	n.w.mu.Lock()
	defer n.w.mu.Unlock()
	n.w.notesCalls = append(n.w.notesCalls, n.name+" "+strings.Join(versions, ","))
	p := n.w.notesPlugins[n.name]
	if p.err != nil {
		return nil, p.err
	}
	out := []doupplugin.NotesReleaseNote{}
	for _, v := range versions {
		if note, ok := p.notes[v]; ok {
			out = append(out, note)
		}
	}
	return append(out, p.extra...), nil
}

// loader is the world's PluginLoader. It resolves plugins as the host would, so an unlocked plugin fails the same way.
func (w *world) loader() doupcore.PluginLoader { return &fakeLoader{w: w} }

type fakeLoader struct{ w *world }

func (l *fakeLoader) LoadPlatform(_ context.Context, plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile,
) (doupcore.Platform, error) {
	spec, err := douphost.Resolve(plugin, lock)
	if err != nil {
		return nil, err
	}
	l.w.mu.Lock()
	defer l.w.mu.Unlock()
	if err := l.w.loadErr[plugin.Name()]; err != nil {
		return nil, err
	}
	l.w.platformLoads = append(l.w.platformLoads, loaded{plugin.Name(), maps.Clone(plugin.With)})
	remote, _ := plugin.With["remote"].(string)
	return &fakePlatform{w: l.w, remote: remote, digest: spec.Digest}, nil
}

func (l *fakeLoader) LoadEcosystem(_ context.Context, plugin *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile,
) (doupcore.Ecosystem, error) {
	spec, err := douphost.Resolve(plugin, lock)
	if err != nil {
		return nil, err
	}
	l.w.mu.Lock()
	defer l.w.mu.Unlock()
	if err := l.w.loadErr[plugin.Name()]; err != nil {
		return nil, err
	}
	l.w.ecosystemLoads = append(l.w.ecosystemLoads, loaded{plugin.Name(), maps.Clone(plugin.With)})
	return &fakeEcosystem{w: l.w, name: plugin.Name(), digest: spec.Digest}, nil
}

type fakeEcosystem struct {
	w      *world
	name   string
	digest string
}

func (e *fakeEcosystem) Digest() string { return e.digest }

func (e *fakeEcosystem) Notes(_ context.Context, name string) (doupcore.NotesContainer, error) {
	e.w.mu.Lock()
	defer e.w.mu.Unlock()
	if _, ok := e.w.notesPlugins[name]; !ok {
		return nil, &douphost.UnknownNotesPluginError{Ecosystem: e.name, Name: name}
	}
	e.w.notesStarts[name]++
	return &fakeNotesContainer{w: e.w, name: name}, nil
}
func (e *fakeEcosystem) Close(context.Context) error    { return nil }
func (c *fakeEcoContainer) Close(context.Context) error { return nil }

func (e *fakeEcosystem) Start(_ context.Context, ws doupcore.Workspace) (doupcore.EcosystemContainer, error) {
	e.w.mu.Lock()
	defer e.w.mu.Unlock()
	e.w.starts = append(e.w.starts, start{e.name, ws.Dir, ws.ReadOnly})
	return &fakeEcoContainer{w: e.w, plugin: e.name, dir: ws.Dir, readOnly: ws.ReadOnly, observer: ws.Observer}, nil
}

type fakeEcoContainer struct {
	w        *world
	plugin   string
	dir      string
	readOnly bool
	observer doupcore.ContainerObserver
}

// manifest is the plugin's manifest, relative to the workspace.
func (c *fakeEcoContainer) manifest() string { return filepath.Join("deps", c.plugin+".txt") }

func (c *fakeEcoContainer) DiscoverDeps(context.Context) ([]doupplugin.Dependency, error) {
	c.w.mu.Lock()
	err := c.w.discoverErr[c.plugin]
	c.w.mu.Unlock()
	if err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Join(c.dir, c.manifest()))
	if errors.Is(err, os.ErrNotExist) {
		return []doupplugin.Dependency{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	deps := []doupplugin.Dependency{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		name, version, ok := strings.Cut(strings.TrimSpace(scanner.Text()), " ")
		if !ok {
			continue
		}
		deps = append(deps, doupplugin.Dependency{
			Name: name, CurrentVersion: version,
			Occurrences: []doupplugin.Occurrence{{ManifestPath: c.manifest(), CurrentVersion: version}},
		})
	}
	return deps, scanner.Err()
}

func (c *fakeEcoContainer) LookupVersions(ctx context.Context, dep doupplugin.Dependency,
) (*doupplugin.Versions, error) {
	c.w.mu.Lock()
	hook := c.w.beforeLookup
	c.w.mu.Unlock()
	if hook != nil {
		if err := hook(ctx, dep.Name); err != nil {
			return nil, err
		}
	}
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if err := c.w.lookupErr[dep.Name]; err != nil {
		return nil, err
	}
	return c.w.versions[dep.Name], nil
}

func (c *fakeEcoContainer) FetchReleaseNotes(_ context.Context, dep doupplugin.Dependency, _ string,
) ([]doupplugin.EcosystemReleaseNote, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	c.w.notesFetched[dep.Name]++
	if c.w.notesErr != nil {
		return nil, c.w.notesErr
	}
	return slices.Clone(c.w.notes[dep.Name]), nil
}

func (c *fakeEcoContainer) ResolveSources(_ context.Context, dep doupplugin.Dependency, versions []string,
) ([]doupplugin.ReleaseSource, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	c.w.resolved = append(c.w.resolved, dep.Name+" "+strings.Join(versions, ","))
	switch {
	case c.w.noResolve:
		return nil, doupplugin.NewError(doupplugin.ErrUnsupported, "unsupported", nil)
	case c.w.resolveErr != nil:
		return nil, c.w.resolveErr
	}
	return slices.Clone(c.w.sources[dep.Name]), nil
}

func (c *fakeEcoContainer) ApplyUpdates(ctx context.Context, dep doupplugin.Dependency, to string) error {
	if c.readOnly {
		return errors.New("the workspace is read-only")
	}
	c.w.mu.Lock()
	c.w.applying++
	c.w.maxApplying = max(c.w.maxApplying, c.w.applying)
	hook, noChange, tools := c.w.beforeApply, c.w.noChange || c.w.noChangeFor[dep.Name], c.w.applyTools
	c.w.mu.Unlock()
	defer func() {
		c.w.mu.Lock()
		c.w.applying--
		c.w.mu.Unlock()
	}()

	// Long enough for concurrent updates to overlap.
	select {
	case <-time.After(50 * time.Millisecond):
	case <-ctx.Done():
		return ctx.Err()
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		c.w.mu.Lock()
		overlapping := c.w.maxApplying >= c.w.overlap
		c.w.mu.Unlock()
		if overlapping {
			break
		}
		select {
		case <-time.After(5 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if c.observer != nil {
		if tools == nil {
			tools = defaultTool
		}
		tools(c.observer, dep.Name, to)
	}
	if hook != nil {
		if err := hook(ctx, dep.Name, to); err != nil {
			return err
		}
	}
	if noChange {
		return nil
	}
	path := filepath.Join(c.dir, c.manifest())
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if name, _, _ := strings.Cut(line, " "); name == dep.Name {
			lines[i] = dep.Name + " " + to
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return err
	}
	c.w.mu.Lock()
	c.w.applied = append(c.w.applied, dep.Name+"@"+to)
	c.w.mu.Unlock()
	return nil
}

type fakePlatform struct {
	w      *world
	remote string
	digest string
}

func (p *fakePlatform) Digest() string              { return p.digest }
func (p *fakePlatform) Close(context.Context) error { return nil }

func (p *fakePlatform) Start(context.Context) (doupcore.PlatformContainer, error) {
	return &fakePlatformContainer{w: p.w, remote: p.remote}, nil
}

type fakePlatformContainer struct {
	w      *world
	remote string
}

func (c *fakePlatformContainer) Close(context.Context) error { return nil }

func (c *fakePlatformContainer) url(number int64) string {
	if c.w.prBase != "" {
		return fmt.Sprintf("%s/pull/%d", c.w.prBase, number)
	}
	return fmt.Sprintf("https://example.com/%s/pull/%d", filepath.Base(filepath.Dir(c.remote)), number)
}

func (c *fakePlatformContainer) CreatePr(_ context.Context, headBranch string,
	content doupplugin.PullRequestContent,
) (doupplugin.PullRequest, error) {
	c.w.mu.Lock()
	hook := c.w.beforeCreate
	c.w.mu.Unlock()
	if hook != nil {
		hook(headBranch)
	}
	if err := exec.Command("git", "--git-dir="+c.remote, "rev-parse", "--verify", "-q",
		"refs/heads/"+headBranch).Run(); err != nil {
		return doupplugin.PullRequest{}, fmt.Errorf("branch %s hasn't been pushed", headBranch)
	}
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	c.w.number++
	pr := &fakePR{Open: true, PullRequest: doupplugin.PullRequest{
		Number: c.w.number, URL: c.url(c.w.number), HeadBranch: headBranch,
	}}
	pr.set(content)
	c.w.prs[c.remote] = append(c.w.prs[c.remote], pr)
	return pr.PullRequest, nil
}

func (pr *fakePR) set(content doupplugin.PullRequestContent) {
	pr.BaseBranch, pr.Title, pr.Body = content.BaseBranch, content.Title, content.Body
	pr.Version, pr.Fingerprint = content.Version, content.Fingerprint
}

func (c *fakePlatformContainer) find(number int64) (*fakePR, error) {
	for _, pr := range c.w.prs[c.remote] {
		if pr.Number == number {
			return pr, nil
		}
	}
	return nil, doupplugin.NewError(doupplugin.ErrNotFound, fmt.Sprintf("no pull request #%d", number), nil)
}

func (c *fakePlatformContainer) UpdatePr(_ context.Context, number int64, content doupplugin.PullRequestContent,
) (doupplugin.PullRequest, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if c.w.updateErr != nil {
		return doupplugin.PullRequest{}, c.w.updateErr
	}
	pr, err := c.find(number)
	if err != nil {
		return doupplugin.PullRequest{}, err
	}
	pr.set(content)
	return pr.PullRequest, nil
}

func (c *fakePlatformContainer) ClosePr(_ context.Context, number int64, comment *string,
) (doupplugin.PullRequest, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if c.w.closeErr != nil {
		return doupplugin.PullRequest{}, c.w.closeErr
	}
	pr, err := c.find(number)
	if err != nil {
		return doupplugin.PullRequest{}, err
	}
	if comment != nil {
		pr.Comments = append(pr.Comments, *comment)
	}
	pr.Open = false
	return pr.PullRequest, nil
}

func (c *fakePlatformContainer) ListOpenPrs(_ context.Context, prefix string) ([]doupplugin.PullRequest, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	out := []doupplugin.PullRequest{}
	for _, pr := range c.w.prs[c.remote] {
		if pr.Open && strings.HasPrefix(pr.HeadBranch, prefix) {
			out = append(out, pr.PullRequest)
		}
	}
	return out, nil
}

// ListNewPrs returns every pull request under the prefix, whatever its state, ignoring since: the fake's pull requests
// have no creation time, so every one counts as created this hour.
func (c *fakePlatformContainer) ListNewPrs(_ context.Context, prefix string, _ time.Time,
) ([]doupplugin.PullRequest, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if c.w.listNewErr != nil {
		return nil, c.w.listNewErr
	}
	out := []doupplugin.PullRequest{}
	for _, pr := range c.w.prs[c.remote] {
		if strings.HasPrefix(pr.HeadBranch, prefix) {
			out = append(out, pr.PullRequest)
		}
	}
	return out, nil
}

func (c *fakePlatformContainer) ListClosedPrs(_ context.Context, branches []string,
) ([]doupplugin.PullRequest, error) {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	out := []doupplugin.PullRequest{}
	for _, pr := range c.w.prs[c.remote] {
		if !pr.Open && !pr.Merged && slices.Contains(branches, pr.HeadBranch) {
			out = append(out, pr.PullRequest)
		}
	}
	return out, nil
}

func (c *fakePlatformContainer) InspectBranches(context.Context, string) (doupplugin.RemoteBranches, error) {
	c.w.mu.Lock()
	inspect := c.w.inspect
	c.w.mu.Unlock()
	if inspect == nil {
		return doupplugin.RemoteBranches{}, doupplugin.NewError(doupplugin.ErrUnsupported, "", nil)
	}
	return inspect()
}

// pr is the remote's pull request from branch, the newest when there are several, nil when there is none.
func (w *world) pr(remote, branch string) *fakePR {
	w.mu.Lock()
	defer w.mu.Unlock()
	var found *fakePR
	for _, pr := range w.prs[remote] {
		if pr.HeadBranch == branch {
			found = pr
		}
	}
	if found == nil {
		return nil
	}
	copied := *found
	return &copied
}

// openPRs are the remote's open pull requests.
func (w *world) openPRs(remote string) []fakePR {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []fakePR
	for _, pr := range w.prs[remote] {
		if pr.Open {
			out = append(out, *pr)
		}
	}
	return out
}

// closePR closes a pull request as a maintainer would, merged or not.
func (w *world) closePR(remote string, number int64, merged bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, pr := range w.prs[remote] {
		if pr.Number == number {
			pr.Open, pr.Merged = false, merged
		}
	}
}

func (w *world) set(fn func(w *world)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	fn(w)
}

// defaultTool is the tool a fake update's plugin runs, unless the world says otherwise.
func defaultTool(o doupcore.ContainerObserver, dep, to string) {
	tool := o.ToolStarted("fake:1", "fake apply "+dep+"@"+to, "/workspace")
	tool.Output(doupsandbox.Stdout, "applying "+dep)
	zero := 0
	tool.Finished(&zero, "")
}
