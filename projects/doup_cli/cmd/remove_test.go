package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

const bunImage = "ghcr.io/brad-jones/doup-openspec/ecosystem-bun"

func renderRemove(profile colorprofile.Profile, report *doupcore.RemoveReport) string {
	var buf bytes.Buffer
	writeRemoveReport(&buf, profile, &secrets{}, report)
	return buf.String()
}

// removedBun is a report of removing bun, with npm not present, & locking go beside a kept github.
func removedBun(dryRun bool) *doupcore.RemoveReport {
	return &doupcore.RemoveReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.RemovedPlugin{
			{Requested: "bun", Name: "bun", Use: "bun@^0.1", Entry: bunImage + "@^0.1", Status: doupcore.RemoveRemoved},
			{Requested: "npm", Name: "npm", Status: doupcore.RemoveNotPresent},
		},
		Written: !dryRun,
		DryRun:  dryRun,
		Lock: &doupcore.LockReport{
			Path: "/repo/doup.lock",
			Plugins: []doupcore.LockedPlugin{
				{Name: "github", Use: "github@^0.1", Image: githubImage, Tag: "0.1.1", Digest: digestA},
				{Name: "go", Use: "go@^0.1", Image: goImage, Tag: "0.1.7", Digest: digestB},
			},
			Removed: []doupcore.LockRemoved{
				{Name: "bun", Image: bunImage, Requirement: "^0.1", Tag: "0.1.3", Digest: digestA},
			},
			Written: !dryRun,
		},
	}
}

// Scenario: "Remove an official plugin".
func TestRemoveRemovesFromTheCurrentDirectory(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "remove", "bun", "./.doup/ecosystems/apm.ts")
	require.Equal(t, 0, r.code, r.stderr)
	require.NotNil(t, r.remove)
	assert.Empty(t, r.remove.StartDir)
	assert.Equal(t, []string{"bun", "./.doup/ecosystems/apm.ts"}, r.remove.Plugins)
	assert.False(t, r.remove.DryRun)
	assert.NotNil(t, r.remove.Logger)
	assert.Nil(t, r.remove.Registry, "core builds the client with the docker config's credentials")
}

// Scenario: "Given directory".
func TestRemoveRemovesFromTheGivenDirectory(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "remove", "bun", "--dir", "../app/src")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "../app/src", r.remove.StartDir)
}

// Scenario: "Dry run".
func TestRemoveDryRun(t *testing.T) {
	r := runDoup(t, nil, fakes{
		remove: func(_ context.Context, opts doupcore.RemoveOptions) (*doupcore.RemoveReport, error) {
			return removedBun(opts.DryRun), nil
		},
	}, "remove", "bun", "npm", "--dry-run")
	require.Equal(t, 0, r.code, r.stderr)
	assert.True(t, r.remove.DryRun)
	assert.Equal(t, ""+
		"● Would remove bun\n"+
		"○ Skipped npm, not present\n"+
		"Dry run: nothing written\n",
		r.stdout)
}

// Scenario: "No plugins".
func TestRemoveNeedsAPlugin(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "remove")
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.remove, "nothing is resolved or written")
	assert.Contains(t, r.stderr, "requires at least 1 arg")
	assert.Empty(t, r.stdout)

	r = runDoup(t, nil, fakes{}, "remove", "bun", "--nope")
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.remove)
}

// Scenario: "Removed & not present".
func TestRemoveReportShowsEachPlugin(t *testing.T) {
	assert.Equal(t, "✔ Removed bun\n○ Skipped npm, not present\n", renderRemove(colorprofile.NoTTY, removedBun(false)))
}

// Scenario: "Nothing present".
func TestRemoveReportOfPluginsNotPresent(t *testing.T) {
	report := &doupcore.RemoveReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins:    []doupcore.RemovedPlugin{{Requested: "npm", Name: "npm", Status: doupcore.RemoveNotPresent}},
	}
	assert.Equal(t, "○ Skipped npm, not present\n", renderRemove(colorprofile.NoTTY, report))
}

// Scenarios: "Another plugin locked too", "Unused entry pruned" & "Stale entry of the same image".
func TestRemoveReportShowsOtherLockChanges(t *testing.T) {
	report := removedBun(false)
	report.Lock.Plugins[1].Status = doupcore.LockAdded // go wasn't locked yet.
	report.Lock.Removed = append(report.Lock.Removed,
		doupcore.LockRemoved{Name: "javascript", Image: "js", Requirement: "^0.1", Tag: "0.1.6", Digest: digestB},
		doupcore.LockRemoved{Name: "bun", Image: bunImage, Requirement: "^0.0", Tag: "0.0.9", Digest: digestB},
	)
	assert.Equal(t, ""+
		"✔ Removed bun\n"+
		"○ Skipped npm, not present\n"+
		"✔ Added go@^0.1 ("+goImage+":0.1.7@sha256:bbbbbbbbbbbb)\n"+
		"✔ Removed javascript@^0.1 (js:0.1.6@sha256:bbbbbbbbbbbb)\n"+
		"✔ Removed bun@^0.0 ("+bunImage+":0.0.9@sha256:bbbbbbbbbbbb)\n",
		renderRemove(colorprofile.NoTTY, report), "only bun's own entry, ^0.1, is folded into its line")
}

// Scenario: "Dry run with another plugin locked".
func TestRemoveDryRunShowsAnEntryThatWouldBeAdded(t *testing.T) {
	report := removedBun(true)
	report.Lock.Plugins[1].Status = doupcore.LockAdded
	assert.Equal(t, ""+
		"● Would remove bun\n"+
		"○ Skipped npm, not present\n"+
		"● Would add go@^0.1 ("+goImage+":0.1.7@sha256:bbbbbbbbbbbb)\n"+
		"Dry run: nothing written\n",
		renderRemove(colorprofile.NoTTY, report))
}

// Scenarios: "Removed", "Not present, asked for by image", "Removed by id" & "Several plugins".
func TestRemoveReportNamesEachPlugin(t *testing.T) {
	report := &doupcore.RemoveReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.RemovedPlugin{
			{Requested: "javascript", Name: "javascript", Use: "javascript@^0.1.6", Status: doupcore.RemoveRemoved},
			{Requested: "go-frontend", Name: "go-frontend", Use: "go@^0.1", Status: doupcore.RemoveRemoved},
			{Requested: "ghcr.io/acme/doup-foo", Name: "acme-doup-foo", Status: doupcore.RemoveNotPresent},
			{Requested: "cargo", Name: "cargo", Use: "cargo@^0.1", Status: doupcore.RemoveRemoved},
		},
		Written: true,
		Lock:    &doupcore.LockReport{Path: "/repo/doup.lock", Written: true},
	}
	assert.Equal(t, ""+
		"✔ Removed javascript\n"+
		"✔ Removed go-frontend\n"+
		"○ Skipped ghcr.io/acme/doup-foo, not present\n"+
		"✔ Removed cargo\n",
		renderRemove(colorprofile.NoTTY, report))
}

// Scenario: "Verbose".
func TestRemoveLogsTheFilesWrittenAtDebug(t *testing.T) {
	remove := func(context.Context, doupcore.RemoveOptions) (*doupcore.RemoveReport, error) {
		return removedBun(false), nil
	}
	r := runDoup(t, nil, fakes{remove: remove}, "remove", "bun", "npm", "-vv")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "wrote doup.yaml")
	assert.Contains(t, r.stderr, "/repo/doup.yaml")
	assert.Contains(t, r.stderr, "wrote doup.lock")
	assert.Contains(t, r.stderr, "/repo/doup.lock")
	assert.NotContains(t, r.stdout, "/repo/")

	r = runDoup(t, nil, fakes{remove: remove}, "remove", "bun", "npm")
	assert.NotContains(t, r.stderr, "wrote")
}

func TestRemoveReportColoursOnlyAddEmphasis(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		styled := renderRemove(colorprofile.ANSI, removedBun(dryRun))
		assert.NotEqual(t, renderRemove(colorprofile.NoTTY, removedBun(dryRun)), styled)
		assert.Equal(t, renderRemove(colorprofile.NoTTY, removedBun(dryRun)), ansiCodes.ReplaceAllString(styled, ""))
	}
}

// Scenario: "Quiet".
func TestRemoveReportIsWrittenWhenQuiet(t *testing.T) {
	r := runDoup(t, nil, fakes{
		remove: func(_ context.Context, opts doupcore.RemoveOptions) (*doupcore.RemoveReport, error) {
			opts.Logger.Error("this is never shown")
			return removedBun(false), nil
		},
	}, "remove", "bun", "npm", "-qq")
	require.Equal(t, 0, r.code) // Scenario: "Success", with npm not present.
	assert.Empty(t, r.stderr)
	assert.Equal(t, renderRemove(colorprofile.NoTTY, removedBun(false)), r.stdout)
}

// Scenarios: "No config", "Version given", "Last ecosystem", "Lock write fails", "Ctrl+C while locking" & "Failure".
func TestRemoveFailuresShowTheirChainWithoutAReport(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"no config": {
			err:  &doupcore.NoConfigError{StartDir: "."},
			want: "no doup.json, doup.yaml or doup.yml was found in . or any parent up to the repo's root",
		},
		"version given": {
			err: &doupcore.UnremovablePluginError{
				Plugin: "go@^0.1", Reason: "plugins are removed by name alone, eg: `go`",
			},
			want: "cannot remove plugin \"go@^0.1\": plugins are removed by name alone, eg: `go`",
		},
		"last ecosystem": {
			err:  &doupcore.LastEcosystemError{ConfigPath: "/repo/doup.yaml"},
			want: "removing the plugins would leave /repo/doup.yaml without an ecosystem, it needs at least one",
		},
		"lock write fails": {
			err: &doupcore.ConfigWrittenError{
				ConfigPath: "/repo/doup.yaml", LockPath: "/repo/doup.lock",
				Err: fmt.Errorf("write lock file: %w", errors.New("permission denied")),
			},
			want: "wrote /repo/doup.yaml but failed to write /repo/doup.lock, `doup lock` retries: " +
				"write lock file: permission denied",
		},
		"registry failure": {
			err: &doupcore.PluginLockError{Plugin: "go", Err: fmt.Errorf("list tags: %w",
				errors.New("unauthorized: the image may not exist or may not be public"))},
			want: `failed to lock plugin "go": list tags: unauthorized: the image may not exist or may not be public`,
		},
		"ctrl+c while locking": {
			err:  context.Canceled,
			want: "context canceled",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := runDoup(t, nil, fakes{
				remove: func(context.Context, doupcore.RemoveOptions) (*doupcore.RemoveReport, error) {
					return nil, tc.err
				},
			}, "remove", "bun")
			assert.Equal(t, 1, r.code)
			assert.Contains(t, r.stderr, tc.want)
			assert.Empty(t, r.stdout)
		})
	}
}
