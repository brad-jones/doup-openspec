package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

func renderAdd(profile colorprofile.Profile, report *doupcore.AddReport) string {
	var buf bytes.Buffer
	writeAddReport(&buf, profile, &secrets{}, report)
	return buf.String()
}

// addedGo is a report of adding go beside a present npm, & locking it beside a kept github.
func addedGo(dryRun bool) *doupcore.AddReport {
	return &doupcore.AddReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.AddedPlugin{
			{Requested: "go", Name: "go", Use: "go@^0.1.7", Status: doupcore.AddAdded},
			{Requested: "npm", Name: "npm", Use: "npm@^2.0", Status: doupcore.AddPresent},
		},
		Written: !dryRun,
		DryRun:  dryRun,
		Lock: &doupcore.LockReport{
			Path: "/repo/doup.lock",
			Plugins: []doupcore.LockedPlugin{
				{Name: "github", Use: "github@^0.1", Image: githubImage, Tag: "0.1.1", Digest: digestA},
				{Name: "go", Use: "go@^0.1.7", Image: goImage, Tag: "0.1.7", Digest: digestB, Status: doupcore.LockAdded},
				{Name: "npm", Use: "npm@^2.0", Image: npmImage, Tag: "2.0.1", Digest: digestA},
			},
			Written: !dryRun,
		},
	}
}

const (
	npmImage = "ghcr.io/brad-jones/doup-openspec/ecosystem-npm"
	goPin    = " (" + goImage + ":0.1.7@sha256:bbbbbbbbbbbb)"
)

// Scenario: "Add an official plugin".
func TestAddAddsFromTheCurrentDirectory(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "add", "go", "ghcr.io/acme/doup-foo:1.0.0")
	require.Equal(t, 0, r.code, r.stderr) // Scenario: "Success".
	require.NotNil(t, r.add)
	assert.Empty(t, r.add.StartDir)
	assert.Equal(t, []string{"go", "ghcr.io/acme/doup-foo:1.0.0"}, r.add.Plugins)
	assert.False(t, r.add.DryRun)
	assert.NotNil(t, r.add.Logger)
	assert.Nil(t, r.add.Registry, "core builds the client with the docker config's credentials")
}

// scriptRepo writes a repo at dir, with a doup.yaml whose platform & ecosystem are pinned to digests (so nothing is
// locked or reaches a registry) & an empty script at each of the slash separated paths given.
func scriptRepo(t *testing.T, dir string, scripts ...string) {
	t.Helper()
	pin := "@sha256:" + strings.Repeat("a", 64)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte("platform: { use: \"ghcr.io/acme/github"+
		pin+"\" }\necosystems:\n  - use: \"ghcr.io/acme/go"+pin+"\"\n"), 0o644))
	for _, script := range scripts {
		path := filepath.Join(dir, filepath.FromSlash(script))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("export {};\n"), 0o644))
	}
}

// scriptEcosystems are the `use` of every ecosystem in the doup.yaml at dir, & its doup.lock (empty when missing).
func scriptEcosystems(t *testing.T, dir string) (uses []string, lock string) {
	t.Helper()
	config, err := os.ReadFile(filepath.Join(dir, "doup.yaml"))
	require.NoError(t, err)
	for _, line := range strings.Split(string(config), "\n") {
		if use, ok := strings.CutPrefix(strings.TrimSpace(line), "- use: "); ok {
			uses = append(uses, strings.Trim(use, `"`))
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "doup.lock"))
	if !errors.Is(err, os.ErrNotExist) {
		require.NoError(t, err)
	}
	return uses, string(data)
}

// Scenario: "Add a script plugin". Adding really runs, in the repo at the dir doup runs in.
func TestAddAddsAScriptPlugin(t *testing.T) {
	var dir string
	r := runDoup(t, nil, fakes{add: func(ctx context.Context, opts doupcore.AddOptions) (*doupcore.AddReport, error) {
		var err error
		dir, err = os.Getwd()
		require.NoError(t, err)
		scriptRepo(t, dir, ".doup/ecosystems/apm.ts")
		return doupcore.Add(ctx, opts)
	}}, "add", "./.doup/ecosystems/apm.ts")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Empty(t, r.add.StartDir)
	assert.Equal(t, []string{"./.doup/ecosystems/apm.ts"}, r.add.Plugins)
	assert.Contains(t, r.stdout, "  added      apm  ./.doup/ecosystems/apm.ts\n")

	uses, lock := scriptEcosystems(t, dir)
	assert.Equal(t, []string{"ghcr.io/acme/go@sha256:" + strings.Repeat("a", 64), "./.doup/ecosystems/apm.ts"}, uses)
	assert.NotContains(t, lock, "apm", "a script is never locked")
}

// Scenario: "Script with a given directory". The script is read from the config's dir, not from DIR.
func TestAddAddsAScriptPluginFromTheGivenDirectory(t *testing.T) {
	app := filepath.Join(t.TempDir(), "app")
	scriptRepo(t, app, "tools/apm.ts")
	r := runDoup(t, nil, fakes{add: doupcore.Add}, "add", "./tools/apm.ts", "--dir", filepath.Join(app, "tools"))
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, filepath.Join(app, "tools"), r.add.StartDir)
	assert.Contains(t, r.stdout, "  added      apm  ./tools/apm.ts\n")
	assert.Contains(t, r.stdout, "wrote "+filepath.Join(app, "doup.yaml")+"\n")

	uses, lock := scriptEcosystems(t, app)
	assert.Equal(t, "./tools/apm.ts", uses[len(uses)-1])
	assert.NotContains(t, lock, "apm")
	assert.NoFileExists(t, filepath.Join(app, "tools", "doup.yaml"))
}

// Scenario: "Script plugin", in "Failures leave both files as they were".
func TestAddRejectsAPythonScriptPlugin(t *testing.T) {
	app := filepath.Join(t.TempDir(), "app")
	scriptRepo(t, app, ".doup/ecosystems/custom.py")
	before, _ := scriptEcosystems(t, app)
	r := runDoup(t, nil, fakes{add: doupcore.Add}, "add", "./.doup/ecosystems/custom.py", "--dir", app)
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "Python script plugins are not supported yet")
	assert.Empty(t, r.stdout)
	after, lock := scriptEcosystems(t, app)
	assert.Equal(t, before, after)
	assert.Empty(t, lock)
}

// Scenario: "Given directory".
func TestAddAddsFromTheGivenDirectory(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "add", "go", "--dir", "../app/src")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "../app/src", r.add.StartDir)
}

// Scenario: "Dry run".
func TestAddDryRun(t *testing.T) {
	r := runDoup(t, nil, fakes{add: func(_ context.Context, opts doupcore.AddOptions) (*doupcore.AddReport, error) {
		return addedGo(opts.DryRun), nil
	}}, "add", "go", "npm", "--dry-run")
	require.Equal(t, 0, r.code, r.stderr)
	assert.True(t, r.add.DryRun)
	assert.Equal(t, ""+
		"● Would add go@^0.1.7"+goPin+"\n"+
		"○ Skipped npm@^2.0, already present\n"+
		"Dry run: nothing written\n",
		r.stdout)
}

// Scenario: "No plugins".
func TestAddNeedsAPlugin(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "add")
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.add, "nothing is resolved or written")
	assert.Contains(t, r.stderr, "requires at least 1 arg")
	assert.Empty(t, r.stdout)

	r = runDoup(t, nil, fakes{}, "add", "go", "--nope")
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.add)
}

// Scenario: "Added & present".
func TestAddReportShowsEachPlugin(t *testing.T) {
	assert.Equal(t, ""+
		"✔ Added go@^0.1.7"+goPin+"\n"+
		"○ Skipped npm@^2.0, already present\n",
		renderAdd(colorprofile.NoTTY, addedGo(false)))
}

// Scenario: "Everything present".
func TestAddReportOfPluginsAllPresent(t *testing.T) {
	report := &doupcore.AddReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins:    []doupcore.AddedPlugin{{Requested: "go", Name: "go", Use: "go@^0.1", Status: doupcore.AddPresent}},
	}
	assert.Equal(t, "○ Skipped go@^0.1, already present\n", renderAdd(colorprofile.NoTTY, report))
}

// Scenarios: "Another plugin locked too", "Present but not yet locked" & "Unused entry pruned".
func TestAddReportShowsOtherLockChanges(t *testing.T) {
	report := addedGo(false)
	report.Lock.Plugins[2].Status = doupcore.LockAdded // npm, present, is locked for the first time.
	report.Lock.Removed = []doupcore.LockRemoved{{
		Name: "javascript", Image: "ghcr.io/brad-jones/doup-openspec/ecosystem-javascript", Requirement: "^0.1",
		Tag: "0.1.6", Digest: digestA,
	}}
	assert.Equal(t, ""+
		"✔ Added go@^0.1.7"+goPin+"\n"+
		"○ Skipped npm@^2.0, already present\n"+
		"✔ Added npm@^2.0 ("+npmImage+":2.0.1@sha256:aaaaaaaaaaaa)\n"+
		"✔ Removed javascript@^0.1 (ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.6@sha256:aaaaaaaaaaaa)\n",
		renderAdd(colorprofile.NoTTY, report))
}

// Scenario: "Dry run with an entry pruned".
func TestAddDryRunShowsAnEntryThatWouldBePruned(t *testing.T) {
	report := addedGo(true)
	report.Lock.Removed = []doupcore.LockRemoved{
		{Name: "javascript", Image: "js", Requirement: "^0.1", Tag: "0.1.6", Digest: digestA},
	}
	assert.Equal(t, ""+
		"● Would add go@^0.1.7"+goPin+"\n"+
		"○ Skipped npm@^2.0, already present\n"+
		"● Would remove javascript@^0.1 (js:0.1.6@sha256:aaaaaaaaaaaa)\n"+
		"Dry run: nothing written\n",
		renderAdd(colorprofile.NoTTY, report))
}

// Scenarios: "Official plugin" & "Several plugins".
func TestAddReportOfSeveralPlugins(t *testing.T) {
	report := &doupcore.AddReport{ConfigPath: "/repo/doup.yaml", Written: true, Lock: &doupcore.LockReport{Written: true}}
	for _, name := range []string{"javascript", "go", "cargo"} {
		report.Plugins = append(report.Plugins, doupcore.AddedPlugin{
			Requested: name, Name: name, Use: name + "@^0.1.6", Status: doupcore.AddAdded,
		})
		report.Lock.Plugins = append(report.Lock.Plugins, doupcore.LockedPlugin{
			Name: name, Use: name + "@^0.1.6", Image: "ghcr.io/brad-jones/doup-openspec/ecosystem-" + name,
			Tag: "0.1.6", Digest: digestA, Status: doupcore.LockAdded,
		})
	}
	assert.Equal(t, ""+
		"✔ Added javascript@^0.1.6 (ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.6@sha256:aaaaaaaaaaaa)\n"+
		"✔ Added go@^0.1.6 (ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.6@sha256:aaaaaaaaaaaa)\n"+
		"✔ Added cargo@^0.1.6 (ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:0.1.6@sha256:aaaaaaaaaaaa)\n",
		renderAdd(colorprofile.NoTTY, report))
}

// Scenario: "No version tags".
func TestAddReportNotesAnImageWithoutVersionTags(t *testing.T) {
	report := &doupcore.AddReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.AddedPlugin{{
			Requested: "ghcr.io/acme/doup-foo", Name: "acme-doup-foo", Use: "ghcr.io/acme/doup-foo",
			Status: doupcore.AddAdded, NoVersionTags: true,
		}},
		Written: true,
		Lock: &doupcore.LockReport{
			Path: "/repo/doup.lock",
			Plugins: []doupcore.LockedPlugin{{
				Name: "acme-doup-foo", Use: "ghcr.io/acme/doup-foo", Image: "ghcr.io/acme/doup-foo", Tag: "latest",
				Digest: digestA, Status: doupcore.LockAdded,
			}},
			Written: true,
		},
	}
	assert.Equal(t,
		"✔ Added ghcr.io/acme/doup-foo (ghcr.io/acme/doup-foo:latest@sha256:aaaaaaaaaaaa), no version tags, using latest\n",
		renderAdd(colorprofile.NoTTY, report))
}

// Scenario: "Pinned to a digest".
func TestAddReportOfAPluginPinnedToADigest(t *testing.T) {
	use := "ghcr.io/acme/doup-foo@" + digestA
	report := &doupcore.AddReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.AddedPlugin{{
			Requested: use, Name: "acme-doup-foo", Use: use, Status: doupcore.AddAdded,
		}},
		Written: true,
		Lock:    &doupcore.LockReport{Path: "/repo/doup.lock"},
	}
	assert.Equal(t, "✔ Added "+use+"\n", renderAdd(colorprofile.NoTTY, report))
}

// Scenario: "Verbose".
func TestAddLogsTheFilesWrittenAtDebug(t *testing.T) {
	add := func(context.Context, doupcore.AddOptions) (*doupcore.AddReport, error) { return addedGo(false), nil }
	r := runDoup(t, nil, fakes{add: add}, "add", "go", "npm", "-vv")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "wrote doup.yaml")
	assert.Contains(t, r.stderr, "/repo/doup.yaml")
	assert.Contains(t, r.stderr, "wrote doup.lock")
	assert.Contains(t, r.stderr, "/repo/doup.lock")
	assert.NotContains(t, r.stdout, "/repo/")

	r = runDoup(t, nil, fakes{add: add}, "add", "go", "npm")
	assert.NotContains(t, r.stderr, "wrote")
}

func TestAddReportColoursOnlyAddEmphasis(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		styled := renderAdd(colorprofile.ANSI, addedGo(dryRun))
		assert.NotEqual(t, renderAdd(colorprofile.NoTTY, addedGo(dryRun)), styled)
		assert.Equal(t, renderAdd(colorprofile.NoTTY, addedGo(dryRun)), ansiCodes.ReplaceAllString(styled, ""))
	}
}

// Scenario: "Quiet".
func TestAddReportIsWrittenWhenQuiet(t *testing.T) {
	r := runDoup(t, nil, fakes{add: func(_ context.Context, opts doupcore.AddOptions) (*doupcore.AddReport, error) {
		opts.Logger.Error("this is never shown")
		return addedGo(false), nil
	}}, "add", "go", "npm", "-qq")
	require.Equal(t, 0, r.code)
	assert.Empty(t, r.stderr)
	assert.Equal(t, renderAdd(colorprofile.NoTTY, addedGo(false)), r.stdout)
}

// Scenarios: "No config", "Script plugin", "Image that doesn't exist" & "Failure".
func TestAddFailuresShowTheirChainWithoutAReport(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"no config": {
			err:  &doupcore.NoConfigError{StartDir: "."},
			want: "no doup.json, doup.yaml or doup.yml was found in . or any parent up to the repo's root",
		},
		"script plugin": {
			err: &doupcore.UnsupportedPluginError{
				Plugin: "./.doup/ecosystems/custom.py", Reason: "Python script plugins are not supported yet",
			},
			want: `cannot add plugin "./.doup/ecosystems/custom.py": Python script plugins are not supported yet`,
		},
		"registry failure": {
			err: &doupcore.PluginLockError{Plugin: "acme", Err: fmt.Errorf("list tags: %w",
				errors.New("unauthorized: the image may not exist or may not be public"))},
			want: `failed to lock plugin "acme": list tags: unauthorized: the image may not exist or may not be public`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := runDoup(t, nil, fakes{add: func(context.Context, doupcore.AddOptions) (*doupcore.AddReport, error) {
				return nil, tc.err
			}}, "add", "go")
			assert.Equal(t, 1, r.code)
			assert.Contains(t, r.stderr, tc.want)
			assert.Empty(t, r.stdout)
		})
	}
}

// Scenario: "Ctrl+C while resolving".
func TestAddCancelledExitsNonZero(t *testing.T) {
	r := runDoup(t, nil, fakes{add: func(context.Context, doupcore.AddOptions) (*doupcore.AddReport, error) {
		return nil, context.Canceled
	}}, "add", "go")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "context canceled")
	assert.Empty(t, r.stdout)
}
