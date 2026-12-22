package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// host is a fake host: it records every tool run & lets a test play Cargo.
type host struct {
	mu   sync.Mutex
	runs []sdk.RunRequest
	fn   func(args []string) error
}

func (h *host) HostVersion(context.Context) (string, error)               { return "test", nil }
func (h *host) HostLog(context.Context, sdk.EcosystemHostLogParams) error { return nil }
func (h *host) HostRun(_ context.Context, params sdk.HostRunParams) (sdk.RunOutput, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.runs = append(h.runs, params.Request)
	if h.fn != nil {
		// Command is sh -c <script> cargo <args...>
		return sdk.RunOutput{}, h.fn(params.Request.Command[4:])
	}
	return sdk.RunOutput{}, nil
}

func (h *host) cargoArgs() []string {
	var out []string
	for _, r := range h.runs {
		out = append(out, strings.Join(r.Command[4:], " "))
	}
	return out
}

// lockWith is a lock file of a workspace member that depends directly on every package given.
const memberHeader = "[package]\nname = \"app\"\nversion = \"0.1.0\"\n"

func lockWith(pkgs ...string) string { return lockFor(pkgs, pkgs...) }

// lockFor is a lock file whose workspace member depends directly on only the direct packages, `name@version`.
func lockFor(direct []string, pkgs ...string) string {
	var b strings.Builder
	b.WriteString("version = 3\n\n[[package]]\nname = \"app\"\nversion = \"0.1.0\"\ndependencies = [\n")
	for _, d := range direct {
		name, ver, _ := strings.Cut(d, "@")
		if _, n, ok := strings.Cut(name, "#"); ok {
			name = n
		}
		b.WriteString("  \"" + name + " " + ver + "\",\n")
	}
	b.WriteString("]\n")
	for _, pkg := range pkgs {
		name, ver, _ := strings.Cut(pkg, "@")
		source := crates
		if strings.Contains(name, "#") {
			source, name, _ = strings.Cut(name, "#")
		}
		b.WriteString("\n[[package]]\nname = \"" + name + "\"\nversion = \"" + ver + "\"\nsource = \"" + source + "\"\n")
	}
	return b.String()
}

func dependencyOf(t *testing.T, p *plugin, name string) sdk.Dependency {
	t.Helper()
	for _, d := range discover(t, p) {
		if d.Name == name {
			return d
		}
	}
	t.Fatalf("no %s", name)
	return sdk.Dependency{}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	return string(data)
}

func TestApplyLocksPreciselyWhenTheRequirementAllowsTheTarget(t *testing.T) {
	p, dir := newPlugin(t, nil)
	manifest := memberHeader + "[dependencies]\nserde = \"1\" # keep\n"
	put(t, dir, "Cargo.toml", manifest)
	put(t, dir, "Cargo.lock", lockWith("serde@1.0.100", "syn@1.0.109"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "Cargo.lock", lockWith("serde@1.0.228", "syn@1.0.109"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "serde"), "1.0.228"))
	assert.Equal(t, manifest, read(t, dir, "Cargo.toml"))
	assert.Equal(
		t,
		[]string{"update --manifest-path /workspace/Cargo.toml --package serde@1.0.100 --precise 1.0.228"},
		h.cargoArgs(),
	)
	run := h.runs[0]
	assert.Equal(t, defaultCargoImage, run.Image)
	assert.Equal(t, "/container-cache", run.Env["HOME"])
	assert.Contains(t, run.Command[2], "CARGO_HOME=/container-cache/cargo-home")
	assert.Contains(t, run.Command[2], "CARGO_HTTP_CAINFO")
	assert.Contains(t, run.Command[2], "rustup default")
}

func TestApplyBumpsRequirementsAndReresolves(t *testing.T) {
	p, dir := newPlugin(t, map[string]string{
		"CARGO_IMAGE": "registry.example/rust:1.90", "CARGO_REGISTRIES_CORP_TOKEN": "placeholder",
	})
	put(t, dir, "Cargo.toml", "[workspace]\nmembers = [\"a\"]\n[workspace.dependencies]\nrand = \"0.8\"\n")
	put(
		t,
		dir,
		"a/Cargo.toml",
		memberHeader+"[dependencies]\nrand = { version = \"0.8\", features = [\"std\"] }\n[dev-dependencies]\nrand = '0.8'\n",
	)
	put(t, dir, "Cargo.lock", lockWith("rand@0.8.5"))
	h := &host{fn: func(args []string) error {
		if strings.Contains(strings.Join(args, " "), "--workspace") {
			put(t, dir, "Cargo.lock", lockWith("rand@0.9.0"))
			return nil
		}
		put(t, dir, "Cargo.lock", lockWith("rand@0.9.1"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "rand"), "0.9.1"))
	assert.Equal(
		t,
		"[workspace]\nmembers = [\"a\"]\n[workspace.dependencies]\nrand = \"0.9\"\n",
		read(t, dir, "Cargo.toml"),
	)
	assert.Equal(
		t,
		memberHeader+"[dependencies]\nrand = { version = \"0.9\", features = [\"std\"] }\n[dev-dependencies]\nrand = '0.9'\n",
		read(t, dir, "a/Cargo.toml"),
	)
	assert.Equal(t, []string{
		"update --workspace --manifest-path /workspace/Cargo.toml",
		"update --manifest-path /workspace/Cargo.toml --package rand@0.9.0 --precise 0.9.1",
	}, h.cargoArgs())
	assert.Equal(t, "registry.example/rust:1.90", h.runs[0].Image)
	assert.Equal(t, "placeholder", h.runs[0].Env["CARGO_REGISTRIES_CORP_TOKEN"])
	assert.Contains(t, read(t, dir, "Cargo.lock"), "0.9.1")
}

func TestApplyLeavesOtherMajorsAlone(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\nsyn = \"2\"\n")
	put(t, dir, "Cargo.lock", lockWith("syn@1.0.109", "syn@2.0.50"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "Cargo.lock", lockWith("syn@1.0.109", "syn@2.0.60"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "syn"), "2.0.60"))
	assert.Equal(
		t,
		[]string{"update --manifest-path /workspace/Cargo.toml --package syn@2.0.50 --precise 2.0.60"},
		h.cargoArgs(),
	)
}

func TestApplyRunsCargoBesideTheLockFile(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "tool/.cargo/config.toml", "[registries.corp]\nindex = \"sparse+https://corp.example/index/\"\n")
	put(t, dir, "tool/Cargo.toml", memberHeader+"[dependencies]\nserde = \"1\"\n")
	put(t, dir, "tool/Cargo.lock", lockWith("serde@1.0.100"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "tool/Cargo.lock", lockWith("serde@1.0.228"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "serde"), "1.0.228"))
	require.Len(t, h.runs, 1)
	require.NotNil(t, h.runs[0].WorkingDir)
	assert.Equal(t, "/workspace/tool", *h.runs[0].WorkingDir, "Cargo reads tool/.cargo/config.toml from its working dir")
	assert.Equal(
		t,
		"update --manifest-path /workspace/tool/Cargo.toml --package serde@1.0.100 --precise 1.0.228",
		h.cargoArgs()[0],
	)
}

func TestApplyAlternateRegistrySpec(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, ".cargo/config.toml", "[registries.corp]\nindex = \"sparse+https://corp.example/index/\"\n")
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\ninternal = { version = \"1\", registry = \"corp\" }\n")
	put(t, dir, "Cargo.lock", lockWith("sparse+https://corp.example/index/#internal@1.0.0"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "Cargo.lock", lockWith("sparse+https://corp.example/index/#internal@1.1.0"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "internal"), "1.1.0"))
	assert.Equal(
		t,
		memberHeader+"[dependencies]\ninternal = { version = \"1\", registry = \"corp\" }\n",
		read(t, dir, "Cargo.toml"),
	)
	assert.Equal(
		t,
		[]string{
			"update --manifest-path /workspace/Cargo.toml --package sparse+https://corp.example/index/#internal@1.0.0 --precise 1.1.0",
		},
		h.cargoArgs(),
	)
}

func TestApplyTwoOccurrencesLockedDifferently(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", "[workspace]\n[dependencies]\nserde = \"1.0.100\"\n")
	put(t, dir, "a/Cargo.toml", memberHeader+"[dependencies]\nserde = \"^1.0.150\"\n")
	put(t, dir, "Cargo.lock", lockWith("serde@1.0.150"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "Cargo.lock", lockWith("serde@1.0.228"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "serde"), "1.0.228"))
	assert.Equal(t, "[workspace]\n[dependencies]\nserde = \"1.0.228\"\n", read(t, dir, "Cargo.toml"))
	assert.Equal(t, memberHeader+"[dependencies]\nserde = \"^1.0.228\"\n", read(t, dir, "a/Cargo.toml"))
}

func TestApplyCRLFAndTwoTables(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(
		t,
		dir,
		"Cargo.toml",
		"[dependencies]\r\nserde = \"1.0.1\"\r\n[dev-dependencies]\r\nserde = { version = \"1.0.1\" }\r\n",
	)
	p.host = &host{}
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "serde"), "1.0.9"))
	assert.Equal(
		t,
		"[dependencies]\r\nserde = \"1.0.9\"\r\n[dev-dependencies]\r\nserde = { version = \"1.0.9\" }\r\n",
		read(t, dir, "Cargo.toml"),
	)
	assert.Empty(t, p.host.(*host).runs, "no lock file, no tool")
}

func TestApplyFailsWhenTheTargetIsNotLocked(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\nserde = \"1\"\n")
	put(t, dir, "Cargo.lock", lockWith("serde@1.0.100"))
	p.host = &host{}
	err := p.apply(t.Context(), dependencyOf(t, p, "serde"), "1.0.228")
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
}

func TestApplyFailedToolIsAContainerError(t *testing.T) {
	p, dir := newPlugin(t, map[string]string{"CARGO_REGISTRIES_CORP_TOKEN": "s3cret"})
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\nserde = \"1\"\n")
	put(t, dir, "Cargo.lock", lockWith("serde@1.0.100"))
	p.host = &host{fn: func([]string) error { return sdk.NewError(sdk.ErrRunFailed, "boom s3cret", nil) }}
	err := p.apply(t.Context(), dependencyOf(t, p, "serde"), "1.0.228")
	require.ErrorIs(t, err, sdk.ErrContainer)
	assert.NotContains(t, err.Error(), "s3cret")
}

func TestApplyValidatesBeforeEditing(t *testing.T) {
	p, dir := newPlugin(t, nil)
	manifest := memberHeader + "[dependencies]\nserde = \"1\"\n"
	put(t, dir, "Cargo.toml", manifest)
	h := &host{}
	p.host = h
	dep := dependencyOf(t, p, "serde")

	escaping := dep
	escaping.Occurrences = []sdk.Occurrence{{ManifestPath: "../outside/Cargo.toml", CurrentVersion: "1"}}
	require.ErrorIs(t, p.apply(t.Context(), escaping, "1.0.2"), sdk.ErrInvalidInput)
	require.ErrorIs(t, p.apply(t.Context(), dep, "not-a-version"), sdk.ErrInvalidInput)
	require.ErrorIs(t, p.apply(t.Context(), dep, "1.0.0"), sdk.ErrInvalidInput, "not higher than the current version")

	stale := dep
	stale.Occurrences = []sdk.Occurrence{{ManifestPath: "Cargo.toml", CurrentVersion: "0.9"}}
	err := p.apply(t.Context(), stale, "1.0.2")
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	assert.Contains(t, err.Error(), "Cargo.toml")

	assert.Equal(t, manifest, read(t, dir, "Cargo.toml"))
	assert.Empty(t, h.runs)
}

func TestApplyRejectsSymlinkedManifests(t *testing.T) {
	p, dir := newPlugin(t, nil)
	outside := t.TempDir()
	put(t, outside, "Cargo.toml", memberHeader+"[dependencies]\nserde = \"1\"\n")
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "linked")))
	p.host = &host{}
	dep := sdk.Dependency{
		Name:           "serde",
		CurrentVersion: "1.0.0",
		Occurrences:    []sdk.Occurrence{{ManifestPath: "linked/Cargo.toml", CurrentVersion: "1"}},
	}
	require.ErrorIs(t, p.apply(t.Context(), dep, "1.0.2"), sdk.ErrInvalidInput)
	assert.Equal(t, memberHeader+"[dependencies]\nserde = \"1\"\n", read(t, outside, "Cargo.toml"))
}

func TestApplyGivesCargoTheCratesIoMirror(t *testing.T) {
	p, dir := newPlugin(t, map[string]string{"CRATES_IO_INDEX": "https://mirror.example/index"})
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\nserde = \"1\"\n")
	put(t, dir, "Cargo.lock", lockWith("serde@1.0.100"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "Cargo.lock", lockWith("serde@1.0.228"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "serde"), "1.0.228"))
	require.Len(t, h.runs, 1)
	assert.Equal(t, []string{
		"update", "--manifest-path", "/workspace/Cargo.toml", "--package", "serde@1.0.100", "--precise", "1.0.228",
		"--config", `source.crates-io.replace-with="doup-mirror"`,
		"--config", `source.doup-mirror.registry="sparse+https://mirror.example/index/"`,
	}, h.runs[0].Command[4:])
}

func TestApplyBringsAResolverPickedNewerVersionBackToTheTarget(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\nfoo = \"^1.0.0\"\n")
	put(t, dir, "Cargo.lock", lockWith("foo@1.0.0"))
	h := &host{fn: func(args []string) error {
		if strings.Contains(strings.Join(args, " "), "--workspace") {
			put(t, dir, "Cargo.lock", lockWith("foo@1.1.0"))
		} else {
			put(t, dir, "Cargo.lock", lockWith("foo@1.0.9"))
		}
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "foo"), "1.0.9"))
	assert.Equal(t, []string{
		"update --workspace --manifest-path /workspace/Cargo.toml",
		"update --manifest-path /workspace/Cargo.toml --package foo@1.1.0 --precise 1.0.9",
	}, h.cargoArgs())
}

func TestApplyKeepsTheProjectsOwnCratesIoReplacement(t *testing.T) {
	p, dir := newPlugin(t, map[string]string{"CRATES_IO_INDEX": "https://mirror.example/index"})
	put(
		t,
		dir,
		".cargo/config.toml",
		"[source.crates-io]\nreplace-with = \"corp\"\n[source.corp]\nregistry = \"sparse+https://corp.example/index/\"\n",
	)
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\nserde = \"1\"\n")
	put(t, dir, "Cargo.lock", lockWith("serde@1.0.100"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "Cargo.lock", lockWith("serde@1.0.228"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "serde"), "1.0.228"))
	assert.Equal(
		t,
		[]string{"update --manifest-path /workspace/Cargo.toml --package serde@1.0.100 --precise 1.0.228"},
		h.cargoArgs(),
	)
}

func TestApplyLeavesAnObsoleteMajorKeptForADependant(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\nfoo = \"1\"\n")
	put(t, dir, "Cargo.lock", lockWith("foo@1.0.0", "bar@0.1.0"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "Cargo.lock", lockWith("foo@1.0.0", "foo@2.0.0", "bar@0.1.0"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "foo"), "2.0.0"))
	assert.Equal(t, []string{"update --workspace --manifest-path /workspace/Cargo.toml"}, h.cargoArgs())
}

func TestApplyScopesNewRequirementsToEachLockFile(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "a/Cargo.toml", memberHeader+"[dependencies]\nfoo = \"1\"\n")
	put(t, dir, "a/Cargo.lock", lockWith("foo@1.0.0", "foo@2.0.0"))
	put(t, dir, "b/Cargo.toml", memberHeader+"[dependencies]\nfoo = \">=1\"\n")
	put(t, dir, "b/Cargo.lock", lockWith("foo@1.0.0"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "b/Cargo.lock", lockWith("foo@2.0.0"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "foo"), "2.0.0"))
	for _, args := range h.cargoArgs() {
		assert.NotContains(t, args, "--precise", "a keeps foo 1 for another dependant & locks 2.0.0 already")
	}
}

func TestApplyLeavesAVersionOnlyADependencyNeeds(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(
		t,
		dir,
		"Cargo.toml",
		"[package]\nname = \"app\"\nversion = \"0.1.0\"\n[dependencies]\nfoo = \"1\"\n[dev-dependencies]\nfoo = \">=1\"\n",
	)
	put(t, dir, "Cargo.lock", lockWith("foo@1.0.0"))
	h := &host{fn: func(args []string) error {
		// bar needs foo 1.0.0, & only the member's dependency moved to 2.0.0.
		put(t, dir, "Cargo.lock", lockFor([]string{"foo@2.0.0", "bar@0.1.0"}, "foo@1.0.0", "foo@2.0.0", "bar@0.1.0"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "foo"), "2.0.0"))
	assert.Equal(t, []string{"update --workspace --manifest-path /workspace/Cargo.toml"}, h.cargoArgs())
}

func TestApplyLeavesAVersionOnlyAPathDependencyNeeds(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(
		t,
		dir,
		"Cargo.toml",
		"[package]\nname = \"app\"\nversion = \"0.1.0\"\n[dependencies]\nfoo = \"1\"\n[dev-dependencies]\nfoo = \">=1\"\n",
	)
	put(t, dir, "Cargo.lock", lockWith("foo@1.0.0"))
	h := &host{fn: func(args []string) error {
		// vendored is a path dependency (no source, not a scanned manifest) that needs foo 1.0.0.
		put(t, dir, "Cargo.lock", lockFor([]string{"foo@2.0.0"}, "foo@1.0.0", "foo@2.0.0")+
			"\n[[package]]\nname = \"vendored\"\nversion = \"0.1.0\"\ndependencies = [\n \"foo 1.0.0\",\n]\n")
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "foo"), "2.0.0"))
	assert.Equal(t, []string{"update --workspace --manifest-path /workspace/Cargo.toml"}, h.cargoArgs())
}

func TestApplyLeavesAnAlternateRegistryVersionKeptTransitively(t *testing.T) {
	p, dir := newPlugin(t, nil)
	const corp = "sparse+https://corp.example/index/"
	put(t, dir, ".cargo/config.toml", "[registries.corp]\nindex = \""+corp+"\"\n")
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\nfoo = { version = \"1\", registry = \"corp\" }\n")
	put(t, dir, "Cargo.lock", lockWith(corp+"#foo@1.0.0"))
	h := &host{fn: func(args []string) error {
		// The workspace also depends on crates.io foo 1.0.0 directly, & corp's foo 1.0.0 is kept for a dependency.
		lock := lockFor([]string{corp + "#foo@2.0.0"}, corp+"#foo@1.0.0", corp+"#foo@2.0.0")
		lock = strings.Replace(lock, "\"foo 2.0.0\",", "\"foo 2.0.0 ("+corp+")\",\n  \"foo 1.0.0 ("+crates+")\",", 1)
		put(t, dir, "Cargo.lock", lock)
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "foo"), "2.0.0"))
	assert.Equal(t, []string{"update --workspace --manifest-path /workspace/Cargo.toml"}, h.cargoArgs())
}

func TestApplyQualifiesAnAmbiguousCratesIoSpec(t *testing.T) {
	p, dir := newPlugin(t, nil)
	const corp = "sparse+https://corp.example/index/"
	put(t, dir, "Cargo.toml", memberHeader+"[dependencies]\nfoo = \"1\"\n")
	put(t, dir, "Cargo.lock", lockFor([]string{"foo@1.0.0"}, "foo@1.0.0", corp+"#foo@1.0.0"))
	h := &host{fn: func(args []string) error {
		put(t, dir, "Cargo.lock", lockFor([]string{"foo@1.0.5"}, "foo@1.0.5", corp+"#foo@1.0.0"))
		return nil
	}}
	p.host = h
	require.NoError(t, p.apply(t.Context(), dependencyOf(t, p, "foo"), "1.0.5"))
	assert.Equal(
		t,
		[]string{"update --manifest-path /workspace/Cargo.toml --package " + crates + "#foo@1.0.0 --precise 1.0.5"},
		h.cargoArgs(),
	)
}
