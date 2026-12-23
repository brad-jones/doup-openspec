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

// removedBun is a report of removing bun, with npm not present, & locking github & go, both kept, which the report
// leaves out.
func removedBun(dryRun bool) *doupcore.RemoveReport {
	return &doupcore.RemoveReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.RemovedPlugin{
			{Requested: "bun", Name: "bun", Use: "bun@^0.1", Status: doupcore.RemoveRemoved},
			{Requested: "npm", Name: "npm", Status: doupcore.RemoveNotPresent},
		},
		Written: !dryRun,
		DryRun:  dryRun,
		Lock: &doupcore.LockReport{
			Path: "/repo/doup.lock",
			Plugins: []doupcore.LockedPlugin{
				{Name: "github", Image: githubImage, Tag: "0.1.1", Digest: digestA, Status: doupcore.LockKept},
				{Name: "go", Image: goImage, Tag: "0.1.7", Digest: digestB, Status: doupcore.LockKept},
			},
			Removed: []string{bunImage + "@^0.1"},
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
		"  would remove  bun  bun@^0.1\n"+
		"  not present   npm\n"+
		"  removed       "+bunImage+"@^0.1\n"+
		"dry run: nothing written\n",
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

// Scenarios: "Removed & not present" & "Both written".
func TestRemoveReportShowsEachPluginTheLockChangesAndBothFiles(t *testing.T) {
	// With no plugin row printed, the removed entry has no name column.
	assert.Equal(t, ""+
		"  removed       bun  bun@^0.1\n"+
		"  not present   npm\n"+
		"  removed       "+bunImage+"@^0.1\n"+
		"wrote /repo/doup.yaml & /repo/doup.lock\n",
		renderRemove(colorprofile.NoTTY, removedBun(false)))
}

// removedPinned is a report of removing a plugin pinned to a digest, which wasn't locked, with the given lock.
func removedPinned(lock *doupcore.LockReport) *doupcore.RemoveReport {
	return &doupcore.RemoveReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins: []doupcore.RemovedPlugin{{
			Requested: "acme-doup-foo", Name: "acme-doup-foo", Use: "ghcr.io/acme/doup-foo@" + digestA,
			Status: doupcore.RemoveRemoved,
		}},
		Written: true,
		Lock:    lock,
	}
}

// Scenario: "Lock up to date".
func TestRemoveReportSaysWhenOnlyTheConfigWasWritten(t *testing.T) {
	report := removedPinned(&doupcore.LockReport{
		Path:    "/repo/doup.lock",
		Plugins: []doupcore.LockedPlugin{{Name: "go", Image: goImage, Tag: "0.1.7", Digest: digestB}},
	})
	assert.Equal(t, ""+
		"  removed       acme-doup-foo  ghcr.io/acme/doup-foo@"+digestA+"\n"+
		"wrote /repo/doup.yaml, /repo/doup.lock is up to date\n",
		renderRemove(colorprofile.NoTTY, report))
}

// Scenario: "Nothing to lock".
func TestRemoveReportSaysWhenThereIsNothingToLock(t *testing.T) {
	report := removedPinned(&doupcore.LockReport{Path: "/repo/doup.lock"})
	assert.Equal(t, ""+
		"  removed       acme-doup-foo  ghcr.io/acme/doup-foo@"+digestA+"\n"+
		"wrote /repo/doup.yaml, no plugins to lock\n",
		renderRemove(colorprofile.NoTTY, report))
}

// Scenario: "Nothing present".
func TestRemoveReportSaysWhenTheConfigIsUnchanged(t *testing.T) {
	report := &doupcore.RemoveReport{
		ConfigPath: "/repo/doup.yaml",
		Plugins:    []doupcore.RemovedPlugin{{Requested: "npm", Name: "npm", Status: doupcore.RemoveNotPresent}},
	}
	assert.Equal(t, ""+
		"  not present   npm\n"+
		"/repo/doup.yaml is unchanged\n",
		renderRemove(colorprofile.NoTTY, report))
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
