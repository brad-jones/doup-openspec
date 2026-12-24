package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The scripts these tests run, as an author writes one. Each imports only the SDK, so needs no network, but the
// one that declares an inline dependency.
const (
	// examplePath is the guide's example, in projects/doup_plugin_ts/README.md.
	examplePath = "../../../doup_plugin_ts/examples/tools.ts"

	// yamlScript reads its dependencies from /workspace/deps.yaml with yaml@2, installed as it starts.
	yamlScript = `import { parse } from "yaml@2";
import { readFileSync } from "node:fs";
import { serveEcosystem } from "@doup/plugin";

serveEcosystem({
  discoverDeps: () => Object.entries(parse(readFileSync("/workspace/deps.yaml", "utf8")) as Record<string, string>)
    .map(([name, version]) => ({ name, registry: null, currentVersion: version, occurrences: [] })),
  lookupVersions: () => null,
  fetchReleaseNotes: () => [],
  applyUpdates: () => {},
});
`

	// envScript answers lookupVersions with what the dependency's name asks: an env var's value, a fetch's status,
	// or a version written into the script, so a test can tell which script ran.
	envScript = `import { serveEcosystem } from "@doup/plugin";

const version = "VERSION";

serveEcosystem({
  discoverDeps: () => [],
  lookupVersions: async ({ dependency: { name } }) => {
    if (name.startsWith("env:")) return { next: process.env[name.slice(4)] ?? "(unset)" };
    if (name.startsWith("fetch:")) {
      try {
        return { next: String((await fetch(name.slice(6))).status) };
      } catch (err) {
        return { next: "failed: " + (err as Error).message };
      }
    }
    return { next: version };
  },
  fetchReleaseNotes: () => [],
  applyUpdates: () => {},
});
`

	// platformScript is a platform plugin, without the optional inspectBranches.
	platformScript = `import { existsSync } from "node:fs";
import { servePlatform } from "@doup/plugin";

const pr = (headBranch) => ({
  number: 1, url: "https://example.com/1", headBranch, baseBranch: "main", version: "1.0.0", fingerprint: "f",
});

servePlatform({
  createPr: () => pr("doup/create"),
  updatePr: () => pr("doup/update"),
  closePr: () => pr("doup/close"),
  listOpenPrs: ({ headBranchPrefix }) => [pr(headBranchPrefix + (existsSync("/workspace") ? "workspace" : "none"))],
  listClosedPrs: () => [],
  listNewPrs: () => [],
});
`
)

// scriptSpec is a TypeScript script plugin's spec, as Resolve makes it.
func scriptSpec(name, file, source string, network *doupconfig.PluginNetwork, with map[string]any) douphost.PluginSpec {
	return douphost.PluginSpec{
		Name: name, Digest: "sha256:test", Network: network, With: with,
		Script: &douphost.ScriptSpec{File: file, Source: []byte(source), Language: doupconfig.LanguageTypeScript},
	}
}

func loadScriptEcosystem(t *testing.T, w *world, spec douphost.PluginSpec) *douphost.Ecosystem {
	t.Helper()
	e, err := w.host.LoadEcosystem(timeout(t, 5*time.Minute), spec)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, e.Close(context.Background())) })
	return e
}

func lookup(t *testing.T, c *douphost.EcosystemContainer, name string) string {
	t.Helper()
	versions, err := c.LookupVersions(timeout(t, 5*time.Minute), doupplugin.Dependency{
		Name: name, Occurrences: []doupplugin.Occurrence{}, CurrentVersion: "0.0.0",
	})
	require.NoError(t, err)
	require.NotNil(t, versions)
	return versions.Next
}

// Scenario: Ecosystem script & SDK import without network: the guide's example, offline, discovers & updates.
func TestScriptEcosystemOffline(t *testing.T) {
	source, err := os.ReadFile(examplePath)
	require.NoError(t, err)
	w := newWorld(t, nil)
	e := loadScriptEcosystem(t, w, scriptSpec("tools", "tools.ts", string(source), offline, nil))

	ws := workspace(t)
	require.NoError(t, os.WriteFile(filepath.Join(ws, "tools.txt"), []byte("cli/cli 2.60.0\n# a comment\n"), 0o644))
	c := startEco(t, e, douphost.Workspace{Dir: ws, ReadOnly: true})
	deps, err := c.DiscoverDeps(timeout(t, 5*time.Minute))
	require.NoError(t, err)
	require.Len(t, deps, 1)
	assert.Equal(t, "cli/cli", deps[0].Name)
	assert.Equal(t, "2.60.0", deps[0].CurrentVersion)
	logged := w.logs.wait(t, func(r record) bool { return strings.Contains(r.Message, "found 1 tools") })
	assert.Equal(t, "tools", logged.Attrs["plugin"], "console.log reached the host as host.log")
	images := strings.Join(running(t, w.rt), " ")
	assert.Contains(
		t,
		images,
		"oven/bun:1-slim",
		"it runs the default runtime image, %s",
		doupconfig.DefaultTypeScriptRuntime,
	)

	writable := startEco(t, e, douphost.Workspace{Dir: ws})
	require.NoError(t, writable.ApplyUpdates(timeout(t, 5*time.Minute), deps[0], "2.61.0"))
	updated, err := os.ReadFile(filepath.Join(ws, "tools.txt"))
	require.NoError(t, err)
	assert.Equal(t, "cli/cli 2.61.0\n# a comment\n", string(updated))
}

// Scenario: Versioned import, through the proxy & its CA, & Install progress.
func TestScriptInstallsItsInlineDependencies(t *testing.T) {
	requireProxyImage(t)
	w := newWorld(t, nil)
	e := loadScriptEcosystem(t, w, scriptSpec("deps", "deps.ts", yamlScript, nil, nil))
	ws := workspace(t)
	require.NoError(t, os.WriteFile(filepath.Join(ws, "deps.yaml"), []byte("serde: 1.0.0\ntokio: 1.40.0\n"), 0o644))
	c := startEco(t, e, douphost.Workspace{Dir: ws, ReadOnly: true})
	// The calls succeed only if the protocol stream held nothing but frames, the install's output going to stderr.
	deps, err := c.DiscoverDeps(timeout(t, 5*time.Minute))
	require.NoError(t, err)
	assert.Equal(t, []string{"serde", "tokio"}, []string{deps[0].Name, deps[1].Name})
	allowed := w.logs.find(func(r record) bool {
		return r.Message == "plugin request" && r.Attrs["plugin"] == "deps" && r.Attrs["decision"] == "allowed"
	})
	assert.NotEmpty(t, allowed, "the install went through the proxy")
}

// Scenario: Install refused by the network rules.
func TestScriptInstallRefused(t *testing.T) {
	requireProxyImage(t)
	w := newWorld(t, nil)
	e := loadScriptEcosystem(t, w, scriptSpec("deps", "deps.ts", yamlScript, &doupconfig.PluginNetwork{
		Allow: []string{"api.example.com"},
	}, nil))
	c := startEco(t, e, douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	_, err := c.DiscoverDeps(timeout(t, 5*time.Minute))
	var crashed *douphost.CrashedError
	require.ErrorAs(t, err, &crashed)
	assert.Contains(t, crashed.Stderr, "yaml", "standard error says which package couldn't be installed")
}

// Scenario: Config & network as for an image: secrets are placeholders, & the plugin's rules apply.
func TestScriptConfigAndNetwork(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, botWithToken(u))
	e := loadScriptEcosystem(t, w, scriptSpec("env", "env.ts", envScript, u.allowing(),
		map[string]any{"github_token": "${secret:github_token}"}))
	c := startEco(t, e, douphost.Workspace{Dir: workspace(t), ReadOnly: true})

	token := lookup(t, c, "env:GITHUB_TOKEN")
	assert.NotEmpty(t, token)
	assert.NotEqual(t, realToken, token, "the script sees the secret's placeholder")
	assert.Equal(t, "200", lookup(t, c, "fetch:"+u.url("/allowed")))
	assert.Equal(t, "403", lookup(t, c, "fetch:https://example.com/"), "refused by the plugin's rules")
}

// Scenario: Platform script.
func TestScriptPlatform(t *testing.T) {
	w := newWorld(t, nil)
	p, err := w.host.LoadPlatform(timeout(t, 5*time.Minute), scriptSpec("forge", "forge.mjs", platformScript, offline,
		nil))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, p.Close(context.Background())) })
	c := startPlatform(t, p)
	prs, err := c.ListOpenPrs(timeout(t, 5*time.Minute), "doup/")
	require.NoError(t, err)
	require.Len(t, prs, 1)
	assert.Equal(t, "doup/none", prs[0].HeadBranch, "a platform container has no /workspace")
	_, err = c.InspectBranches(timeout(t, 5*time.Minute), "doup/")
	assert.True(t, douphost.IsUnsupported(err), "inspectBranches was left out: %v", err)
}

// Scenario: Edited after loading.
func TestScriptRunsAsLoaded(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(repo, ".git"), 0o755))
	script := filepath.Join(repo, "versioned.ts")
	require.NoError(t, os.WriteFile(script, []byte(strings.Replace(envScript, "VERSION", "1.0.0", 1)), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "doup.yaml"),
		[]byte("platform: { use: github@^0.1 }\necosystems:\n  - use: ./versioned.ts\n    network: false\n"), 0o644))
	loaded, err := doupconfig.Load[doupconfig.DoupRepoConfigFile](doupconfig.WithStartDir(repo),
		doupconfig.WithEnviron(nil))
	require.NoError(t, err)
	spec, err := douphost.Resolve(&loaded.Merged.Ecosystems[0], nil)
	require.NoError(t, err)

	w := newWorld(t, nil)
	e := loadScriptEcosystem(t, w, spec)
	require.NoError(t, os.WriteFile(script, []byte(strings.Replace(envScript, "VERSION", "2.0.0", 1)), 0o644))
	c := startEco(t, e, douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	assert.Equal(t, "1.0.0", lookup(t, c, "version"), "the script as it was loaded runs")
}

// Scenario: Unknown runtime image.
func TestScriptRuntimeImageMissing(t *testing.T) {
	image := "ghcr.io/brad-jones/doup-openspec/no-such-bun:1"
	w := newWorld(t, &doupconfig.DoupBotConfigFile{ScriptRuntimes: doupconfig.ScriptRuntimes{TypeScript: image}})
	e := loadScriptEcosystem(t, w, scriptSpec("tools", "tools.ts", envScript, offline, nil))
	_, err := e.Start(timeout(t, 5*time.Minute), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"tools"`)
	assert.Contains(t, err.Error(), image)
}

// The SDK bundle doup embeds is what task host:generate builds from the TypeScript projects now. Only on Linux, as
// bun build may write paths or line endings differently elsewhere.
func TestSDKBundleIsFresh(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the bundle is checked on Linux, see ADR-0068")
	}
	bun, err := exec.LookPath("bun")
	require.NoError(t, err, "bun must be on the PATH, as pixi puts it")
	out := t.TempDir()
	build := exec.Command(bun, "../../scripts/bundle-sdk.ts", out)
	output, err := build.CombinedOutput()
	require.NoError(t, err, string(output))
	for _, name := range []string{"index.js", "package.json", "sdk.go"} {
		want, err := os.ReadFile(filepath.Join(out, name))
		require.NoError(t, err)
		got, err := os.ReadFile(filepath.Join("../../gen/sdk/typescript", name))
		require.NoError(t, err)
		assert.True(t, bytes.Equal(want, got), "gen/sdk/typescript/%s is stale, run `pixi run -- task host:generate`",
			name)
	}
}
