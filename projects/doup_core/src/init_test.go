package src

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
)

const (
	officialGitHub = "brad-jones/doup-openspec/platform-github"
	officialGoEco  = "brad-jones/doup-openspec/ecosystem-go"
	officialProxy  = "brad-jones/doup-openspec/proxy"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// officialRegistry is a test registry standing in for ghcr.io, where the official plugins' short names always point:
// every request to ghcr.io is sent to it instead.
func officialRegistry(t *testing.T) *testRegistry {
	t.Helper()
	r := newTestRegistry(t)
	original := remote.DefaultTransport
	remote.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "ghcr.io" {
			return original.RoundTrip(req)
		}
		redirected := req.Clone(req.Context())
		redirected.URL.Scheme, redirected.URL.Host, redirected.Host = "http", r.host, r.host
		resp, err := original.RoundTrip(redirected)
		if resp != nil {
			// As if ghcr.io answered, which go-containerregistry reads the scheme to use from.
			resp.Request = req
		}
		return resp, err
	})
	t.Cleanup(func() { remote.DefaultTransport = original })
	return r
}

// releasedPlugins pushes `platform-github` 0.1.0 & 0.1.1, `ecosystem-go` 0.1.1, 0.2.0-beta.1 & latest, & the proxy's
// latest.
func releasedPlugins(t *testing.T) *testRegistry {
	t.Helper()
	r := officialRegistry(t)
	r.push(t, officialGitHub, "0.1.0")
	r.push(t, officialGitHub, "0.1.1")
	for _, tag := range []string{"0.1.1", "0.2.0-beta.1", "latest"} {
		r.push(t, officialGoEco, tag)
	}
	r.push(t, officialProxy, "latest")
	r.requests()
	return r
}

// initDiscovery is a repo on github.com, at a temp dir holding files (path to contents).
func initDiscovery(t *testing.T, files map[string]string) *InitDiscovery {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, ".git"), 0o755))
	for path, contents := range files {
		full := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(contents), 0o644))
	}
	return &InitDiscovery{Root: root, Origin: "https://github.com/acme/app"}
}

// repoFiles are every file of the repo at root but `.git`, with their contents.
func repoFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		files[filepath.ToSlash(rel)] = string(data)
		return nil
	}))
	return files
}

func initOptions(discovery *InitDiscovery, platform InitPlatform, ecosystems ...string) InitOptions {
	return InitOptions{
		Discovery: discovery,
		Plan:      InitPlan{Platform: platform, Ecosystems: ecosystems},
		Version:   "0.2.0",
	}
}

func gitHub() GitHubSettings { return GitHubSettings{Repository: "acme/app"} }

func gitHubWithActions() GitHubSettings {
	settings := gitHub()
	settings.Actions = &GitHubActions{Schedule: Schedule{Kind: ScheduleDaily, Hour: 4}}
	return settings
}

// initFails sets up the repo, expecting it to fail without writing anything.
func initFails(t *testing.T, opts InitOptions) error {
	t.Helper()
	before := repoFiles(t, opts.Discovery.Root)
	_, err := Init(t.Context(), opts)
	require.Error(t, err)
	assert.Equal(t, before, repoFiles(t, opts.Discovery.Root), "nothing is written")
	return err
}

func initConfig(t *testing.T, root string) *doupconfig.DoupRepoConfigFile {
	t.Helper()
	config, err := doupconfig.FromFile[doupconfig.DoupRepoConfigFile](filepath.Join(root, "doup.yaml"))
	require.NoError(t, err)
	return config
}

func TestIsRelease(t *testing.T) {
	assert.True(t, IsRelease("0.2.0"))
	assert.True(t, IsRelease("1.20.3"))
	for _, version := range []string{"0.0.0-dev", "0.2.0-rc.1", "v0.2.0", "dev", "0.2", ""} {
		assert.False(t, IsRelease(version), version)
	}
}

// Scenario: "github.com".
func TestRendersTheRepoConfig(t *testing.T) {
	text := renderRepoConfig("0.2.0", gitHub(), "github@^0.1.1", []string{"go@^0.1.1"})
	assert.Equal(t, `# The doup config of this repo, see https://github.com/brad-jones/doup-openspec
$schema: https://raw.githubusercontent.com/brad-jones/doup-openspec/v0.2.0/projects/doup_config/src/schemas/repo.schema.json

# Shared with every plugin. Secrets are referenced as ${secret:NAME}, plugins only ever see a placeholder.
with:
  github_token: ${secret:github_token}

# Where doup opens pull requests with the updates it finds.
platform:
  use: github@^0.1.1
  with:
    github_repository: acme/app

# The kinds of dependencies doup keeps up to date, `+"`doup add` & `doup remove`"+` change them.
ecosystems:
  - use: go@^0.1.1
`, string(text))
}

// Scenario: "Enterprise Server".
func TestRendersTheRepoConfigOfAnEnterpriseServer(t *testing.T) {
	settings := gitHub()
	settings.APIURL = "https://ghe.example.com/api/v3"
	text := renderRepoConfig("0.2.0", settings, "github@^0.1.1", []string{"go@^0.1.1"})
	assert.Contains(t, string(text), "  with:\n    github_repository: acme/app\n"+
		"    github_api_url: https://ghe.example.com/api/v3\n\n")
}

// Scenario: "Valid config".
func TestTheRenderedRepoConfigLoads(t *testing.T) {
	enterprise := gitHub()
	enterprise.APIURL = "https://ghe.example.com/api/v3"
	for _, settings := range []GitHubSettings{gitHub(), enterprise} {
		text := renderRepoConfig("0.2.0", settings, "github@^0.1.1", []string{"go@^0.1.1"})
		config, err := doupconfig.FromYAML[doupconfig.DoupRepoConfigFile](text)
		require.NoError(t, err, string(text))
		assert.Equal(t, "github@^0.1.1", config.Platform.Use)
		assert.Equal(t, "acme/app", config.Platform.With["github_repository"])
		assert.Equal(t, "${secret:github_token}", config.With["github_token"])
		assert.Equal(t, settings.APIURL != "", config.Platform.With["github_api_url"] != nil)
		assert.Len(t, config.Ecosystems, 1)
	}
}

func TestQuotesOnlyValuesYAMLWouldMisread(t *testing.T) {
	for _, plain := range []string{"acme/app", "${secret:github_token}", "https://api.github.com", "go@^0.1.1", "Etc/GMT+10"} {
		assert.Equal(t, plain, yamlScalar(plain))
	}
	for value, quoted := range map[string]string{
		"":     `""`,
		"true": `"true"`,
		"On":   `"On"`,
		"1.0":  `"1.0"`,
		"a b":  `"a b"`,
		"a:":   `"a:"`,
		"#a":   `"#a"`,
		"a<b":  `"a<b"`,
	} {
		assert.Equal(t, quoted, yamlScalar(value), value)
	}
}

// Scenario: "No ecosystems".
func TestInitNeedsAnEcosystem(t *testing.T) {
	r := releasedPlugins(t)
	err := initFails(t, initOptions(initDiscovery(t, nil), gitHub()))
	assert.ErrorIs(t, err, ErrNoInitEcosystems)
	assert.Zero(t, r.requests(), "no registry is reached")
}

// Scenario: "No platform".
func TestInitNeedsAPlatform(t *testing.T) {
	r := releasedPlugins(t)
	err := initFails(t, initOptions(initDiscovery(t, nil), nil, "go"))
	assert.ErrorIs(t, err, ErrNoInitPlatform)
	assert.Zero(t, r.requests())
}

// Scenario: "Unknown ecosystem".
func TestInitRejectsAnUnknownEcosystem(t *testing.T) {
	r := releasedPlugins(t)
	err := initFails(t, initOptions(initDiscovery(t, nil), gitHub(), "go", "bun"))
	var unknown *UnknownEcosystemError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, "bun", unknown.Name)
	assert.EqualError(t, err, `"bun" is not an official ecosystem, the official ecosystems are: go`)
	assert.Zero(t, r.requests())
}

func TestInitRejectsInvalidSettings(t *testing.T) {
	r := releasedPlugins(t)
	err := initFails(t, initOptions(initDiscovery(t, nil), GitHubSettings{Repository: "acme"}, "go"))
	assert.ErrorContains(t, err, "is not an owner/name")
	assert.Zero(t, r.requests())
}

func TestInitRejectsADevelopmentVersion(t *testing.T) {
	r := releasedPlugins(t)
	for _, version := range []string{"0.0.0-dev", "0.2.0-rc.1"} {
		opts := initOptions(initDiscovery(t, nil), gitHub(), "go")
		opts.Version = version
		err := initFails(t, opts)
		var notARelease *NotAReleaseError
		require.ErrorAs(t, err, &notARelease, version)
		assert.Zero(t, r.requests(), "no registry is reached")
	}
}

// Scenarios: "Pinned", "Duplicate ecosystem" & "Locked".
func TestInitPinsAndLocksThePlugins(t *testing.T) {
	releasedPlugins(t)
	discovery := initDiscovery(t, nil)
	report, err := Init(t.Context(), initOptions(discovery, gitHub(), "go", "go"))
	require.NoError(t, err)
	assert.Equal(t, []string{"github@^0.1.1", "go@^0.1.1"}, report.Plugins)

	config := initConfig(t, discovery.Root)
	assert.Equal(t, "github@^0.1.1", config.Platform.Use)
	require.Len(t, config.Ecosystems, 1)
	assert.Equal(t, "go@^0.1.1", config.Ecosystems[0].Use)
	assert.Equal(t, string(renderRepoConfig("0.2.0", gitHub(), "github@^0.1.1", []string{"go@^0.1.1"})),
		repoFiles(t, discovery.Root)["doup.yaml"])

	assert.Equal(t, "doup.lock", report.Lock.Path)
	assert.True(t, report.Lock.Written)
	lock := readLock(t, discovery.Root)
	for _, plugin := range config.Plugins() {
		locked, ok := lock.Find(plugin.Reference())
		require.True(t, ok, plugin.Use)
		assert.Equal(t, "0.1.1", locked.Tag, plugin.Use)
		assert.NotEmpty(t, locked.Digest, plugin.Use)
	}
	proxy, ok := lock.Proxy()
	require.True(t, ok)
	assert.Equal(t, doupconfig.OfficialProxyRepository, proxy.Name)
	assert.Equal(t, "latest", proxy.Tag)
	assert.NotEmpty(t, proxy.Digest)
}

// Scenario: "No release".
func TestInitUsesTheShortNameOfAnImageWithoutReleases(t *testing.T) {
	r := officialRegistry(t)
	r.push(t, officialGitHub, "0.1.1")
	r.push(t, officialGoEco, "latest")
	r.push(t, officialProxy, "latest")
	discovery := initDiscovery(t, nil)
	report, err := Init(t.Context(), initOptions(discovery, gitHub(), "go"))
	require.NoError(t, err)
	assert.Equal(t, []string{"github@^0.1.1", "go"}, report.Plugins)
	assert.Contains(t, repoFiles(t, discovery.Root)["doup.yaml"], "ecosystems:\n  - use: go\n")
}

// Scenarios: "JSON config replaced", "Report" & "YAML extension replaced".
func TestInitReplacesExistingConfigsAndWorkflows(t *testing.T) {
	releasedPlugins(t)
	discovery := initDiscovery(t, map[string]string{
		"doup.json":                  "{}",
		"doup.yml":                   "x: y",
		".github/workflows/doup.yml": "name: old",
		".github/workflows/ci.yaml":  "name: ci",
	})
	discovery.ExistingConfig = "doup.json"
	report, err := Init(t.Context(), initOptions(discovery, gitHubWithActions(), "go"))
	require.NoError(t, err)
	assert.Equal(t, &InitReport{
		ConfigPath: "doup.yaml",
		Removed:    []string{"doup.json", "doup.yml", ".github/workflows/doup.yml"},
		Plugins:    []string{"github@^0.1.1", "go@^0.1.1"},
		CIFiles:    []string{".github/workflows/doup.yaml"},
		Lock:       report.Lock,
	}, report)
	require.NotNil(t, report.Lock)
	assert.Len(t, report.Lock.Plugins, 2)

	files := repoFiles(t, discovery.Root)
	assert.ElementsMatch(t,
		[]string{"doup.yaml", "doup.lock", ".github/workflows/doup.yaml", ".github/workflows/ci.yaml"}, keys(files))
	assert.Equal(t, gitHubWithActions().renderWorkflow("0.2.0"), files[".github/workflows/doup.yaml"])
	located, err := doupconfig.LocateFile[doupconfig.DoupRepoConfigFile](discovery.Root)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(discovery.Root, "doup.yaml"), located)
}

// Scenario: "No GitHub Actions".
func TestInitWithoutGitHubActionsLeavesAnExistingWorkflow(t *testing.T) {
	releasedPlugins(t)
	discovery := initDiscovery(t, map[string]string{".github/workflows/doup.yaml": "name: mine"})
	report, err := Init(t.Context(), initOptions(discovery, gitHub(), "go"))
	require.NoError(t, err)
	assert.Empty(t, report.CIFiles)
	assert.Equal(t, "name: mine", repoFiles(t, discovery.Root)[".github/workflows/doup.yaml"])
}

// Scenario: "Unreadable lock".
func TestInitRefusesAnUnreadableLock(t *testing.T) {
	r := releasedPlugins(t)
	discovery := initDiscovery(t, map[string]string{"doup.lock": "not = [valid", "doup.json": "{}"})
	err := initFails(t, initOptions(discovery, gitHubWithActions(), "go"))
	var unreadable *UnreadableLockError
	require.ErrorAs(t, err, &unreadable)
	assert.Equal(t, "doup.lock", unreadable.Path)
	assert.Contains(t, err.Error(), "doup.lock can't be read, remove it")
	assert.Zero(t, r.requests())
}

// Scenario: "Registry unreachable".
func TestInitWritesNothingWhenTheRegistryFails(t *testing.T) {
	r := releasedPlugins(t)
	r.fail = "platform-github"
	discovery := initDiscovery(t, map[string]string{"doup.json": "{}"})
	err := initFails(t, initOptions(discovery, gitHubWithActions(), "go"))
	var lockErr *PluginLockError
	require.ErrorAs(t, err, &lockErr)
	assert.Equal(t, "github", lockErr.Plugin)
}

// An existing lock is planned against, keeping the entries the new config still uses.
func TestInitKeepsLockedEntries(t *testing.T) {
	releasedPlugins(t)
	discovery := initDiscovery(t, nil)
	_, err := Init(t.Context(), initOptions(discovery, gitHub(), "go"))
	require.NoError(t, err)
	report, err := Init(t.Context(), initOptions(discovery, gitHub(), "go"))
	require.NoError(t, err)
	assert.False(t, report.Lock.Written)
	for _, plugin := range report.Lock.Plugins {
		assert.Equal(t, LockKept, plugin.Status, plugin.Name)
	}
}

// Scenario: "Writing the lock fails".
func TestInitReportsWhatItWroteWhenTheLockFails(t *testing.T) {
	releasedPlugins(t)
	discovery := initDiscovery(t, map[string]string{"doup.json": "{}"})
	work, err := planInit(t.Context(), initOptions(discovery, gitHub(), "go"))
	require.NoError(t, err)
	work.lock.report.Path = filepath.Join(discovery.Root, "missing", "doup.lock")
	_, err = work.write(t.Context())
	var writeErr *InitWriteError
	require.ErrorAs(t, err, &writeErr)
	assert.Equal(t, []string{"doup.yaml"}, writeErr.Written)
	assert.Equal(t, []string{"doup.json"}, writeErr.Removed)
	assert.Equal(t, "doup.lock", writeErr.Path)
	assert.Contains(t, err.Error(), "wrote doup.yaml & removed doup.json but failed to write doup.lock, "+
		"`doup lock` retries: ")
}

// A cancellation once everything is planned, but before writing starts, writes nothing.
func TestInitWritesNothingOnceCancelledAfterPlanning(t *testing.T) {
	releasedPlugins(t)
	discovery := initDiscovery(t, map[string]string{"doup.json": "{}"})
	work, err := planInit(t.Context(), initOptions(discovery, gitHubWithActions(), "go"))
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = work.write(ctx)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, map[string]string{"doup.json": "{}"}, repoFiles(t, discovery.Root))
}

func TestInitStopsResolvingWhenCancelled(t *testing.T) {
	releasedPlugins(t)
	discovery := initDiscovery(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := Init(ctx, initOptions(discovery, gitHub(), "go"))
	assert.ErrorIs(t, err, context.Canceled)
	var lockErr *PluginLockError
	assert.ErrorAs(t, err, &lockErr)
	assert.Empty(t, repoFiles(t, discovery.Root))
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
