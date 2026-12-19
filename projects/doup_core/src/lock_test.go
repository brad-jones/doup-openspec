package src

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testRegistry is an in-memory registry over plain HTTP on 127.0.0.1, recording every request's path.
type testRegistry struct {
	host string
	// fail answers 404 to requests whose path contains it, when set.
	fail string

	mu    sync.Mutex
	paths []string
}

func newTestRegistry(t *testing.T) *testRegistry {
	t.Helper()
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	r := &testRegistry{}
	handler := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.paths = append(r.paths, req.URL.Path)
		fail := r.fail
		r.mu.Unlock()
		if fail != "" && strings.Contains(req.URL.Path, fail) {
			http.NotFound(w, req)
			return
		}
		handler.ServeHTTP(w, req)
	}))
	t.Cleanup(server.Close)
	r.host = strings.TrimPrefix(server.URL, "http://")
	return r
}

// push pushes a random image as repository:tag (repository without the registry) & returns its digest.
func (r *testRegistry) push(t *testing.T, repository, tag string) string {
	t.Helper()
	image, err := random.Image(64, 1)
	require.NoError(t, err)
	ref, err := name.NewTag(r.host + "/" + repository + ":" + tag)
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, image))
	digest, err := image.Digest()
	require.NoError(t, err)
	return digest.String()
}

// requested is how many requests reached repository (without the registry), & forgets them.
func (r *testRegistry) requested(repository string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, path := range r.paths {
		if strings.Contains(path, "/"+repository+"/") {
			n++
		}
	}
	r.paths = nil
	return n
}

func (r *testRegistry) image(repository string) string { return r.host + "/" + repository }

// lockRepo is a repo with a doup.yaml of a platform & ecosystems, & returns its root.
func lockRepo(t *testing.T, platform string, ecosystems ...string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	writeLockConfig(t, dir, platform, ecosystems...)
	return dir
}

func writeLockConfig(t *testing.T, dir, platform string, ecosystems ...string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("platform: { use: \"" + platform + "\" }\necosystems:\n")
	for _, e := range ecosystems {
		b.WriteString("  - use: \"" + e + "\"\n")
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte(b.String()), 0o644))
}

func readLock(t *testing.T, dir string) *doupconfig.DoupLockFile {
	t.Helper()
	lock, err := doupconfig.LoadLock(filepath.Join(dir, "doup.lock"))
	require.NoError(t, err)
	return lock
}

func findLocked(t *testing.T, report *LockReport, plugin string) LockedPlugin {
	t.Helper()
	for _, p := range report.Plugins {
		if p.Name == plugin {
			return p
		}
	}
	t.Fatalf("%s isn't in the report", plugin)
	return LockedPlugin{}
}

// pinned is a platform pinned to a digest, so never locked.
func pinned(r *testRegistry) string {
	return r.image("acme/github") + "@" + digestA
}

// Scenario: "From a subdirectory".
func TestLockFromASubdirectory(t *testing.T) {
	r := newTestRegistry(t)
	digest := r.push(t, "acme/bun", "0.1.3")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "src"), 0o755))

	report, err := Lock(t.Context(), LockOptions{StartDir: filepath.Join(dir, "src")})
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "doup.lock"), report.Path)
	assert.True(t, report.Written)
	locked, ok := readLock(t, dir).Find((&doupconfig.DoupRepoPlugin{Use: r.image("acme/bun") + "@^0.1"}).Reference())
	require.True(t, ok)
	assert.Equal(t, digest, locked.Digest)
}

// Scenario: "No config".
func TestLockWithoutAConfig(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	var noConfig *NoConfigError
	require.ErrorAs(t, err, &noConfig)
	assert.NoFileExists(t, filepath.Join(dir, "doup.lock"))
}

// Scenario: "Env override ignored".
func TestLockIgnoresEnvOverrides(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/github", "1.0.0")
	r.push(t, "acme/bun", "latest")
	dir := lockRepo(t, r.image("acme/github")+"@^1", r.image("acme/bun"))
	t.Setenv("DOUP_REPO_PLATFORM__USE", r.image("acme/github")+"@^2")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	assert.Equal(t, "1.0.0", findLocked(t, report, "acme-github").Tag)
}

// Scenario: "Highest in range".
func TestLockHighestInRange(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.2")
	want := r.push(t, "acme/bun", "0.1.3")
	r.push(t, "acme/bun", "0.2.0")
	r.push(t, "acme/bun", "latest")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	bun := findLocked(t, report, "acme-bun")
	assert.Equal(t, LockedPlugin{
		Name: "acme-bun", Image: r.image("acme/bun"), Tag: "0.1.3", Digest: want,
		Status: LockAdded,
	}, bun)
}

// Scenario: "No match".
func TestLockNoMatchingTag(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.3")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^3")

	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	var noMatch *NoMatchingTagError
	require.ErrorAs(t, err, &noMatch)
	assert.Equal(t, NoMatchingTagError{Plugin: "acme-bun", Image: r.image("acme/bun"), Range: "^3"}, *noMatch)
	assert.Contains(t, err.Error(), "^3")
	assert.NoFileExists(t, filepath.Join(dir, "doup.lock"))
}

// Scenarios: "Latest" & "Pinned digest".
func TestLockExactTagAndPinned(t *testing.T) {
	r := newTestRegistry(t)
	want := r.push(t, "acme/bun", "latest")
	dir := lockRepo(t, pinned(r), r.image("acme/bun"))

	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	require.Len(t, report.Plugins, 1, "the pinned platform isn't locked")
	assert.Equal(t, "latest", report.Plugins[0].Tag)
	assert.Equal(t, want, report.Plugins[0].Digest)
	assert.Zero(t, r.requested("acme/github"), "no registry is asked about a pinned plugin")
	require.Len(t, readLock(t, dir).Images(), 1)
}

// Scenario: "Newer version available".
func TestLockedPluginsStayLocked(t *testing.T) {
	r := newTestRegistry(t)
	first := r.push(t, "acme/bun", "0.1.3")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	r.push(t, "acme/bun", "0.1.4")
	r.requested("acme/bun")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	assert.Equal(t, LockedPlugin{
		Name: "acme-bun", Image: r.image("acme/bun"), Tag: "0.1.3", Digest: first,
		Status: LockKept,
	}, report.Plugins[0])
	assert.Zero(t, r.requested("acme/bun"))
}

// Scenario: "Range edited".
func TestLockAnEditedRange(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.3")
	r.push(t, "acme/bun", "0.2.1")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	writeLockConfig(t, dir, pinned(r), r.image("acme/bun")+"@^0.2")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	assert.Equal(t, "0.2.1", report.Plugins[0].Tag)
	assert.Equal(t, LockAdded, report.Plugins[0].Status)
	assert.Equal(t, []string{r.image("acme/bun") + "@^0.1"}, report.Removed)
	versions := readLock(t, dir).Images()[0].Versions
	require.Len(t, versions, 1)
	assert.Equal(t, "^0.2", versions[0].Requirement)
}

// Scenario: "Upgrade within range".
func TestLockUpgradeWithinRange(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.3")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	want := r.push(t, "acme/bun", "0.1.4")
	config, err := os.ReadFile(filepath.Join(dir, "doup.yaml"))
	require.NoError(t, err)

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Upgrade: []string{"acme-bun"}})
	require.NoError(t, err)
	assert.Equal(t, LockedPlugin{
		Name: "acme-bun", Image: r.image("acme/bun"), Tag: "0.1.4", Digest: want,
		Status: LockUpgraded,
	}, report.Plugins[0])
	assert.True(t, report.Written)
	after, err := os.ReadFile(filepath.Join(dir, "doup.yaml"))
	require.NoError(t, err)
	assert.Equal(t, string(config), string(after))
}

// Scenario: "Moved tag".
func TestLockUpgradeAMovedTag(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "latest")
	dir := lockRepo(t, pinned(r), r.image("acme/bun"))
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	moved := r.push(t, "acme/bun", "latest")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, UpgradeAll: true})
	require.NoError(t, err)
	assert.Equal(t, moved, report.Plugins[0].Digest)
	assert.Equal(t, LockUpgraded, report.Plugins[0].Status)
}

func TestLockAnUpgradeToTheSameVersionIsKept(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.3")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, UpgradeAll: true})
	require.NoError(t, err)
	assert.Equal(t, LockKept, report.Plugins[0].Status)
	assert.False(t, report.Written)
}

// Scenario: "Unknown plugin".
func TestLockUpgradeAnUnknownPlugin(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "latest")
	dir := lockRepo(t, pinned(r), r.image("acme/bun"))
	r.requested("acme/bun")

	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Upgrade: []string{"nope"}})
	var unknown *UnknownPluginError
	require.ErrorAs(t, err, &unknown)
	assert.Contains(t, err.Error(), `"nope"`)
	assert.Zero(t, r.requested("acme/bun"))
	assert.NoFileExists(t, filepath.Join(dir, "doup.lock"))
}

// Scenario: "Plugin removed".
func TestLockRemovesUnusedEntries(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.3")
	r.push(t, "acme/npm", "1.0.0")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1", r.image("acme/npm")+"@^1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	writeLockConfig(t, dir, pinned(r), r.image("acme/bun")+"@^0.1")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{r.image("acme/npm") + "@^1"}, report.Removed)
	images := readLock(t, dir).Images()
	require.Len(t, images, 1)
	assert.Equal(t, r.image("acme/bun"), images[0].Name)
}

// Scenario: "Unchanged".
func TestLockWritesOnlyAChangedLock(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.3")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	path := filepath.Join(dir, "doup.lock")
	require.NoError(t, os.Chmod(path, 0o444), "a write would fail")
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	assert.False(t, report.Written)
}

func TestLockWritesNothingWhenNothingIsLocked(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@"+digestB)
	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	assert.False(t, report.Written)
	assert.NoFileExists(t, filepath.Join(dir, "doup.lock"))
}

// Scenario: "Registry fails".
func TestLockLeavesTheFileWhenARegistryFails(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.3")
	r.push(t, "acme/npm", "1.0.0")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	before, err := os.ReadFile(filepath.Join(dir, "doup.lock"))
	require.NoError(t, err)
	writeLockConfig(t, dir, pinned(r), r.image("acme/bun")+"@^0.1", r.image("acme/go")+"@^1",
		r.image("acme/npm")+"@^1")
	r.fail = "/acme/npm/"

	_, err = Lock(t.Context(), LockOptions{StartDir: dir})
	var lockErr *PluginLockError
	require.ErrorAs(t, err, &lockErr)
	assert.Contains(t, []string{"acme-npm", "acme-go"}, lockErr.Plugin, "whichever failed first")
	after, err := os.ReadFile(filepath.Join(dir, "doup.lock"))
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

// Scenario: "Report".
func TestLockReport(t *testing.T) {
	r := newTestRegistry(t)
	bunDigest := r.push(t, "acme/bun", "0.1.3")
	r.push(t, "acme/go", "1.0.0")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1", r.image("acme/go")+"@^1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	npmDigest := r.push(t, "acme/npm", "1.2.0")
	writeLockConfig(t, dir, pinned(r), r.image("acme/bun")+"@^0.1", r.image("acme/npm")+"@^1")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	assert.Equal(t, &LockReport{
		Path: filepath.Join(dir, "doup.lock"),
		Plugins: []LockedPlugin{
			{Name: "acme-bun", Image: r.image("acme/bun"), Tag: "0.1.3", Digest: bunDigest, Status: LockKept},
			{Name: "acme-npm", Image: r.image("acme/npm"), Tag: "1.2.0", Digest: npmDigest, Status: LockAdded},
		},
		Removed: []string{r.image("acme/go") + "@^1"},
		Written: true,
	}, report)
}

// planLock locks a config edited in memory, against the lock beside its file, without writing anything.
func TestPlanLockOfAnEditedConfigWritesNothing(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.3")
	npmDigest := r.push(t, "acme/npm", "1.2.0")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@^0.1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	configBefore, err := os.ReadFile(filepath.Join(dir, "doup.yaml"))
	require.NoError(t, err)
	lockBefore, err := os.ReadFile(filepath.Join(dir, "doup.lock"))
	require.NoError(t, err)

	config, err := loadRepoConfigFile(dir)
	require.NoError(t, err)
	config.Ecosystems = append(config.Ecosystems, doupconfig.DoupRepoPlugin{Use: r.image("acme/npm") + "@^1"})
	plan, err := planLock(t.Context(), config, config.LockPath(), LockOptions{})
	require.NoError(t, err)

	assert.True(t, plan.changed)
	assert.False(t, plan.report.Written)
	npm := findLocked(t, plan.report, "acme-npm")
	assert.Equal(t, LockAdded, npm.Status)
	assert.Equal(t, npmDigest, npm.Digest)
	assert.Equal(t, LockKept, findLocked(t, plan.report, "acme-bun").Status)
	configAfter, err := os.ReadFile(filepath.Join(dir, "doup.yaml"))
	require.NoError(t, err)
	assert.Equal(t, string(configBefore), string(configAfter))
	lockAfter, err := os.ReadFile(filepath.Join(dir, "doup.lock"))
	require.NoError(t, err)
	assert.Equal(t, string(lockBefore), string(lockAfter))
}

func proxyBot(image string) *doupconfig.DoupBotConfigFile {
	return &doupconfig.DoupBotConfigFile{Proxy: doupconfig.ProxyConfig{Image: image}}
}

func lockedProxy(t *testing.T, dir string) (doupconfig.LockedProxy, bool) {
	t.Helper()
	return readLock(t, dir).Proxy()
}

// Scenarios: "A custom proxy image is locked too" & "A locked proxy stays locked".
func TestLockLocksTheProxyImage(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/proxy", "1.2.0")
	want := r.push(t, "acme/proxy", "1.2.3")
	r.push(t, "acme/proxy", "2.0.0")
	dir := lockRepo(t, pinned(r), r.image("acme/eco")+"@"+digestA)
	bot := proxyBot(r.image("acme/proxy") + "@^1")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Bot: bot})
	require.NoError(t, err)
	assert.Equal(t, &LockedPlugin{
		Name: "proxy", Image: r.image("acme/proxy"), Tag: "1.2.3", Digest: want, Status: LockAdded,
	}, report.Proxy)
	proxy, ok := lockedProxy(t, dir)
	require.True(t, ok)
	assert.Equal(t, doupconfig.LockedProxy{
		Name: r.image("acme/proxy"), Requirement: "^1", Tag: "1.2.3", Digest: want,
	}, proxy)

	r.push(t, "acme/proxy", "1.3.0")
	r.requested("acme/proxy")
	report, err = Lock(t.Context(), LockOptions{StartDir: dir, Bot: bot})
	require.NoError(t, err)
	assert.Equal(t, LockKept, report.Proxy.Status)
	assert.Equal(t, "1.2.3", report.Proxy.Tag)
	assert.Zero(t, r.requested("acme/proxy"), "a locked proxy isn't looked up")
	assert.False(t, report.Written)
}

// Scenario: "The official proxy image by default".
func TestLockLocksTheOfficialProxyByDefault(t *testing.T) {
	r := officialRegistry(t)
	want := r.push(t, officialProxy, "latest")
	dir := lockRepo(t, pinned(r), r.image("acme/eco")+"@"+digestA)

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Bot: &doupconfig.DoupBotConfigFile{}})
	require.NoError(t, err)
	assert.Equal(t, LockedPlugin{
		Name: "proxy", Image: doupconfig.OfficialProxyRepository, Tag: "latest", Digest: want, Status: LockAdded,
	}, *report.Proxy)
}

// Scenario: "Upgrading the proxy".
func TestLockUpgradesTheProxyImage(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/proxy", "latest")
	dir := lockRepo(t, pinned(r), r.image("acme/eco")+"@"+digestA)
	bot := proxyBot(r.image("acme/proxy"))
	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Bot: bot})
	require.NoError(t, err)

	moved := r.push(t, "acme/proxy", "latest")
	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Bot: bot, Upgrade: []string{"proxy"}})
	require.NoError(t, err)
	assert.Equal(t, LockUpgraded, report.Proxy.Status)
	proxy, _ := lockedProxy(t, dir)
	assert.Equal(t, moved, proxy.Digest)
}

// Scenario: "A pinned or disabled proxy isn't locked".
func TestLockLeavesAPinnedOrDisabledProxyOut(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/proxy", "latest")
	dir := lockRepo(t, pinned(r), r.image("acme/eco")+"@"+digestA)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Bot: proxyBot(r.image("acme/proxy"))})
	require.NoError(t, err)
	_, ok := lockedProxy(t, dir)
	require.True(t, ok)
	r.requested("acme/proxy")

	for name, bot := range map[string]*doupconfig.DoupBotConfigFile{
		"pinned":   proxyBot(r.image("acme/proxy") + "@" + digestA),
		"disabled": {Proxy: doupconfig.ProxyConfig{Disabled: true}},
	} {
		t.Run(name, func(t *testing.T) {
			report, err := Lock(t.Context(), LockOptions{StartDir: dir, Bot: bot})
			require.NoError(t, err)
			assert.Nil(t, report.Proxy)
			assert.Zero(t, r.requested("acme/proxy"))
			_, ok := lockedProxy(t, dir)
			assert.False(t, ok, "the stale entry is removed")
			_, err = Lock(t.Context(), LockOptions{StartDir: dir, Bot: proxyBot(r.image("acme/proxy"))})
			require.NoError(t, err)
			r.requested("acme/proxy")
		})
	}
}

// Scenario: "Without a bot config the proxy entry is left alone".
func TestLockWithoutABotLeavesTheProxyEntry(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/proxy", "latest")
	dir := lockRepo(t, pinned(r), r.image("acme/eco")+"@"+digestA)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Bot: proxyBot(r.image("acme/proxy"))})
	require.NoError(t, err)
	before, _ := lockedProxy(t, dir)

	report, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	assert.Nil(t, report.Proxy)
	after, ok := lockedProxy(t, dir)
	require.True(t, ok)
	assert.Equal(t, before, after)

	_, err = Lock(t.Context(), LockOptions{StartDir: dir, Upgrade: []string{"proxy"}})
	var unknown *UnknownPluginError
	require.ErrorAs(t, err, &unknown)
}

func TestLockAnInvalidProxyImage(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockRepo(t, pinned(r), r.image("acme/eco")+"@"+digestA)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Bot: proxyBot("proxy")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "proxy image")
}
